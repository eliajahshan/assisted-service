package nmstate

import (
	"context"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/openshift/assisted-service/internal/common"
	"github.com/openshift/assisted-service/internal/operators/api"
	"github.com/openshift/assisted-service/models"
)

// Covers api_tests/test_nmstate_operator.py::TestNmstateOperator::test_nmstate_operator_sanity.
// Selecting the nmstate operator on a supported cluster passes its requirement
// validation and produces the OLM manifests used at install time. Booting nodes
// and waiting for the operator to become available stay in the API test.
var _ = Describe("test_nmstate_operator_sanity", func() {
	It("accepts nmstate on a supported cluster and generates its install manifests", func() {
		operator := NewNmstateOperator(common.GetTestLog())
		cluster := &common.Cluster{Cluster: models.Cluster{
			OpenshiftVersion: "4.17.0",
			CPUArchitecture:  "x86_64",
		}}

		results, err := operator.ValidateCluster(context.Background(), cluster)
		Expect(err).NotTo(HaveOccurred())
		Expect(results).To(ConsistOf(api.ValidationResult{
			Status:       api.Success,
			ValidationId: string(models.ClusterValidationIDNmstateRequirementsSatisfied),
		}))

		manifests, extra, err := operator.GenerateManifests(cluster)
		Expect(err).NotTo(HaveOccurred())
		Expect(manifests).To(HaveKey("50_openshift-nmstate_ns.yaml"))
		Expect(manifests).To(HaveKey("50_openshift-nmstate_operator_group.yaml"))
		Expect(string(manifests["50_openshift-nmstate_subscription.yaml"])).To(ContainSubstring("name: " + SubscriptionName))
		Expect(extra).NotTo(BeEmpty())

		monitored := operator.GetMonitoredOperator()
		Expect(monitored.Name).To(Equal(Name))
		Expect(monitored.Namespace).To(Equal(Namespace))
		Expect(monitored.OperatorType).To(Equal(models.OperatorTypeOlm))
	})
})
