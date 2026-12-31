package host

import (
	"encoding/json"

	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/swag"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/openshift/assisted-service/internal/common"
	"github.com/openshift/assisted-service/internal/network"
	"github.com/openshift/assisted-service/models"
)

// Covers api_tests/test_net_isolated.py::TestNetIsolated::test_isolated_network.
// On a none-platform cluster, a master and a worker belong to the L3 majority
// on the primary network. They still belong to that majority after an isolated
// network address is added for each of them. Creating the libvirt network and
// restarting the agent stay in the API test.
var _ = Describe("test_isolated_network", func() {
	const primaryCIDR = "192.168.126.0/24"

	It("keeps the master and worker in the majority group after an isolated network is attached", func() {
		clusterID := strfmt.UUID(uuid.New().String())
		type node struct {
			id       strfmt.UUID
			role     models.HostRole
			primary  string
			isolated string
		}
		nodes := []node{
			{id: strfmt.UUID(uuid.New().String()), role: models.HostRoleMaster, primary: "192.168.126.10", isolated: "192.168.109.10"},
			{id: strfmt.UUID(uuid.New().String()), role: models.HostRoleMaster, primary: "192.168.126.11"},
			{id: strfmt.UUID(uuid.New().String()), role: models.HostRoleMaster, primary: "192.168.126.12"},
			{id: strfmt.UUID(uuid.New().String()), role: models.HostRoleWorker, primary: "192.168.126.20", isolated: "192.168.109.20"},
			{id: strfmt.UUID(uuid.New().String()), role: models.HostRoleWorker, primary: "192.168.126.21"},
		}

		hosts := make([]*models.Host, 0, len(nodes))
		for _, n := range nodes {
			id := n.id
			hosts = append(hosts, &models.Host{
				ID:        &id,
				ClusterID: &clusterID,
				Role:      n.role,
			})
		}

		connectivityFor := func(includeIsolated bool) string {
			connected := map[strfmt.UUID][]string{}
			for _, n := range nodes {
				addresses := []string{n.primary}
				if includeIsolated && n.isolated != "" {
					addresses = append(addresses, n.isolated)
				}
				connected[n.id] = addresses
			}
			raw, err := json.Marshal(network.Connectivity{L3ConnectedAddresses: connected})
			Expect(err).NotTo(HaveOccurred())
			return string(raw)
		}

		cluster := &common.Cluster{Cluster: models.Cluster{
			ID:                    &clusterID,
			Platform:              &models.Platform{Type: common.PlatformTypePtr(models.PlatformTypeNone)},
			UserManagedNetworking: swag.Bool(true),
			Hosts:                 hosts,
			MachineNetworks:       []*models.MachineNetwork{{Cidr: primaryCIDR}},
			ClusterNetworks:       []*models.ClusterNetwork{{Cidr: "10.128.0.0/14"}},
			ServiceNetworks:       []*models.ServiceNetwork{{Cidr: "172.30.0.0/16"}},
		}}
		v := &validator{log: common.GetTestLog()}

		assertMajority := func(includeIsolated bool) {
			cluster.ConnectivityMajorityGroups = connectivityFor(includeIsolated)
			for _, index := range []int{0, 3} {
				status, message := v.belongsToMajorityGroup(&validationContext{
					host:    hosts[index],
					cluster: cluster,
				})
				Expect(status).To(Equal(ValidationSuccess))
				Expect(message).To(Equal("Host has connectivity to the majority of hosts in the cluster"))
			}
		}

		assertMajority(false)
		assertMajority(true)
	})
})
