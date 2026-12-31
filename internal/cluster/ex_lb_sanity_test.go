package cluster

import (
	"github.com/go-openapi/strfmt"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/openshift/assisted-service/internal/common"
	"github.com/openshift/assisted-service/models"
	"github.com/sirupsen/logrus"
)

// Covers api_tests/test_ex_lb.py::TestExLb::test_ex_lb_sanity.
// A user-managed load balancer is accepted for installation when the API and
// ingress VIPs belong to a machine network, including when hosts have not
// reported those addresses as free. Preparing nodes and waiting for the
// cluster to install stay in the API test.
var _ = Describe("test_ex_lb_sanity", func() {
	It("accepts a user-managed load balancer for installation", func() {
		clusterID := strfmt.UUID(uuid.New().String())
		newHost := func() *models.Host {
			id := strfmt.UUID(uuid.New().String())
			return &models.Host{
				ClusterID:  &clusterID,
				InfraEnvID: clusterID,
				ID:         &id,
				Inventory:  common.GenerateTestDefaultInventory(),
			}
		}
		validator := clusterValidator{log: logrus.New()}
		preprocessContext := &clusterPreprocessContext{
			clusterId:               clusterID,
			hasHostsWithInventories: true,
			cluster: &common.Cluster{Cluster: models.Cluster{
				ID:              &clusterID,
				MachineNetworks: []*models.MachineNetwork{{Cidr: "1.2.3.0/24"}},
				APIVips:         []*models.APIVip{{ClusterID: clusterID, IP: "1.2.3.5"}},
				IngressVips:     []*models.IngressVip{{ClusterID: clusterID, IP: "1.2.3.6"}},
				Hosts:           []*models.Host{newHost(), newHost(), newHost()},
				LoadBalancer:    &models.LoadBalancer{Type: models.LoadBalancerTypeUserManaged},
			}},
		}

		status, message := validator.areApiVipsValid(preprocessContext)
		Expect(status).To(Equal(ValidationSuccess))
		Expect(message).To(ContainSubstring("api vip 1.2.3.5 is valid"))

		status, message = validator.areIngressVipsValid(preprocessContext)
		Expect(status).To(Equal(ValidationSuccess))
		Expect(message).To(ContainSubstring("ingress vip 1.2.3.6 is valid"))

		status, message = validator.isMachineCidrEqualsToCalculatedCidr(preprocessContext)
		Expect(status).To(Equal(ValidationSuccess))
		Expect(message).To(Equal("Calculating machine network CIDR is not enabled: User Managed Load Balancer"))
	})
})
