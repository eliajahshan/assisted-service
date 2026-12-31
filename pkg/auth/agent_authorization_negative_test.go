package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/swag"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/openshift/assisted-service/client"
	"github.com/openshift/assisted-service/client/installer"
	"github.com/openshift/assisted-service/internal/common"
	"github.com/openshift/assisted-service/models"
	paramctx "github.com/openshift/assisted-service/pkg/context"
	"github.com/openshift/assisted-service/pkg/ocm"
	"github.com/openshift/assisted-service/restapi"
	"github.com/patrickmn/go-cache"
	"github.com/pkg/errors"
	"github.com/sirupsen/logrus"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

// Covers api_tests/test_auth.py::TestAuth::test_agent_authorization_negative.
// An agent authenticated with another user's pull secret is denied the cluster
// and host calls from that test with 404. An empty pull secret fails
// authentication with 401. Cluster bring-up and installation waiting stay in
// the API test.
var _ = Describe("test_agent_authorization_negative", func() {
	const (
		ownerPullSecret   = "owner-pull-secret"
		foreignPullSecret = "foreign-pull-secret"
		ownerUser         = "user1"
		foreignUser       = "user2"
	)

	var (
		db                                      *gorm.DB
		dbName                                  string
		server                                  *httptest.Server
		ownerClient, foreignClient, emptyClient *client.AssistedInstall
		clusterID, hostID                       strfmt.UUID
		ctrl                                    *gomock.Controller
	)

	BeforeEach(func() {
		db, dbName = common.PrepareTestDB()
		clusterID = strfmt.UUID(uuid.New().String())
		hostID = strfmt.UUID(uuid.New().String())
		Expect(db.Model(&common.Cluster{}).Create(map[string]interface{}{
			"ID": clusterID, "Name": "owned-cluster", "UserName": ownerUser, "OrgID": "org1",
			"Kind": models.ClusterKindCluster,
		}).Error).NotTo(HaveOccurred())
		Expect(db.Model(&common.InfraEnv{}).Create(map[string]interface{}{
			"ID": clusterID, "Name": "owned-infra-env", "UserName": ownerUser, "OrgID": "org1",
			"ClusterID": clusterID,
		}).Error).NotTo(HaveOccurred())

		ctrl = gomock.NewController(GinkgoT())
		ocmAuth := ocm.NewMockOCMAuthentication(ctrl)
		ocmAuth.EXPECT().AuthenticatePullSecret(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, pullSecret string) (*ocm.AuthPayload, error) {
				switch pullSecret {
				case ownerPullSecret:
					return &ocm.AuthPayload{Username: ownerUser, Email: "user1@example.com"}, nil
				case foreignPullSecret:
					return &ocm.AuthPayload{Username: foreignUser, Email: "user2@example.com"}, nil
				case "":
					return nil, common.NewInfraError(http.StatusUnauthorized, errors.New("empty pull secret"))
				default:
					return nil, common.NewInfraError(http.StatusUnauthorized, errors.Errorf("unexpected pull secret %q", pullSecret))
				}
			}).AnyTimes()

		ocmAuthz := ocm.NewMockOCMAuthorization(ctrl)
		ocmAuthz.EXPECT().CapabilityReview(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(false, nil).AnyTimes()
		ocmAuthz.EXPECT().AccessReview(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(true, nil).AnyTimes()

		ocmClient := &ocm.Client{
			Authentication: ocmAuth,
			Authorization:  ocmAuthz,
			Cache:          cache.New(time.Hour, 30*time.Minute),
		}
		_, jwkCert := GetTokenAndCert(false)
		log := logrus.New()
		log.SetOutput(os.Stderr)
		authn := NewRHSSOAuthenticator(
			&Config{AuthType: TypeRHSSO, JwkCert: string(jwkCert)},
			ocmClient,
			log,
			nil,
		)
		authz := NewAuthzHandler(
			&Config{AuthType: TypeRHSSO, EnableOrgTenancy: false},
			ocmClient,
			log,
			db,
		)

		handler, err := restapi.Handler(restapi.Config{
			AuthAgentAuth:       authn.AuthAgentAuth,
			AuthUserAuth:        authn.AuthUserAuth,
			APIKeyAuthenticator: authn.CreateAuthenticator(),
			Authorizer:          authz.CreateAuthorizer(),
			InstallerAPI:        fakeInventory{},
			Logger:              logrus.Printf,
			InnerMiddleware:     paramctx.ContextHandler(),
		})
		Expect(err).NotTo(HaveOccurred())

		server = httptest.NewServer(handler)
		newClient := func(pullSecret string) *client.AssistedInstall {
			return client.New(client.Config{
				URL: &url.URL{
					Scheme: client.DefaultSchemes[0],
					Host:   strings.TrimPrefix(server.URL, "http://"),
					Path:   client.DefaultBasePath,
				},
				AuthInfo: AgentAuthHeaderWriter(pullSecret),
			})
		}
		ownerClient = newClient(ownerPullSecret)
		foreignClient = newClient(foreignPullSecret)
		emptyClient = newClient("")
	})

	AfterEach(func() {
		server.Close()
		ctrl.Finish()
		common.DeleteTestDB(db, dbName)
	})

	expectStatus := func(err error, status int) {
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(fmt.Sprintf("[%d]", status)))
	}

	agentCalls := func(cli *client.AssistedInstall) []struct {
		name string
		call func() error
	} {
		ctx := context.Background()
		return []struct {
			name string
			call func() error
		}{
			{
				name: "get cluster details",
				call: func() error {
					_, err := cli.Installer.V2GetCluster(ctx, &installer.V2GetClusterParams{ClusterID: clusterID})
					return err
				},
			},
			{
				name: "register host",
				call: func() error {
					_, err := cli.Installer.V2RegisterHost(ctx, &installer.V2RegisterHostParams{
						InfraEnvID: clusterID,
						NewHostParams: &models.HostCreateParams{
							HostID: &hostID,
						},
					})
					return err
				},
			},
			{
				name: "get next step",
				call: func() error {
					_, err := cli.Installer.V2GetNextSteps(ctx, &installer.V2GetNextStepsParams{
						InfraEnvID: clusterID,
						HostID:     hostID,
					})
					return err
				},
			},
			{
				name: "post step result",
				call: func() error {
					_, err := cli.Installer.V2PostStepReply(ctx, &installer.V2PostStepReplyParams{
						InfraEnvID: clusterID,
						HostID:     hostID,
						Reply: &models.StepReply{
							StepType: models.StepTypeInventory,
							StepID:   "inventory-e048e0db",
							ExitCode: 0,
							Output:   "null",
						},
					})
					return err
				},
			},
			{
				name: "update install progress",
				call: func() error {
					_, err := cli.Installer.V2UpdateHostInstallProgress(ctx, &installer.V2UpdateHostInstallProgressParams{
						InfraEnvID: clusterID,
						HostID:     hostID,
						HostProgress: &models.HostProgress{
							CurrentStage: models.HostStageFailed,
						},
					})
					return err
				},
			},
			{
				name: "download kubeconfig-noingress",
				call: func() error {
					file, err := os.CreateTemp("", "kubeconfig")
					Expect(err).NotTo(HaveOccurred())
					defer os.Remove(file.Name())
					_, err = cli.Installer.V2DownloadClusterCredentials(ctx, &installer.V2DownloadClusterCredentialsParams{
						ClusterID: clusterID,
						FileName:  "kubeconfig-noingress",
					}, file)
					return err
				},
			},
			{
				name: "complete installation",
				call: func() error {
					_, err := cli.Installer.V2CompleteInstallation(ctx, &installer.V2CompleteInstallationParams{
						ClusterID: clusterID,
						CompletionParams: &models.CompletionParams{
							IsSuccess: swag.Bool(true),
						},
					})
					return err
				},
			},
		}
	}

	It("denies a foreign pull secret and an empty pull secret", func() {
		for _, agentCall := range agentCalls(foreignClient) {
			By("foreign pull secret: " + agentCall.name)
			expectStatus(agentCall.call(), http.StatusNotFound)
		}
		for _, agentCall := range agentCalls(emptyClient) {
			By("empty pull secret: " + agentCall.name)
			expectStatus(agentCall.call(), http.StatusUnauthorized)
		}
	})

	It("allows the owning pull secret to read the cluster", func() {
		_, err := ownerClient.Installer.V2GetCluster(context.Background(), &installer.V2GetClusterParams{ClusterID: clusterID})
		Expect(err).NotTo(HaveOccurred())
	})
})
