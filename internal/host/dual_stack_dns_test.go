package host

import (
	"encoding/json"

	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/swag"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/openshift/assisted-service/models"
)

// Covers api_tests/test_dns_server_connection.py::TestDnsServerConnection::test_dual_stack_validation_host_dns_connection.
// Blocking DNS to quay.io on both families makes release-domain resolution fail.
// An IPv6 answer alone makes it succeed, which is what the API test checks after
// removing the IPv6 iptables block. Applying iptables and waiting for hosts stay
// in the API test.
//
// The API test is skipped for MGMT-15213, and isReleaseDomainResolvedCorrectly is
// commented out for the same bug. This test calls the resolution rule that function uses.
var _ = Describe("test_dual_stack_validation_host_dns_connection", func() {
	const domain = "quay.io"

	resolutionContext := func(v4 []strfmt.IPv4, v6 []strfmt.IPv6) *validationContext {
		raw, err := json.Marshal(&models.DomainResolutionResponse{
			Resolutions: []*models.DomainResolutionResponseDomain{{
				DomainName:    swag.String(domain),
				IPV4Addresses: v4,
				IPV6Addresses: v6,
			}},
		})
		Expect(err).NotTo(HaveOccurred())
		return &validationContext{
			host: &models.Host{DomainNameResolutions: string(raw)},
			inventory: &models.Inventory{
				Interfaces: []*models.Interface{{
					IPV4Addresses: []string{"192.168.127.10/24"},
					IPV6Addresses: []string{"1001:db9::10/64"},
				}},
			},
		}
	}

	It("fails while both address families are blocked and succeeds from an IPv6 answer", func() {
		status, message := checkDomainNameResolution(resolutionContext(nil, nil), domain, domain, "release image host")
		Expect(status).To(Equal(ValidationFailure))
		Expect(message).To(ContainSubstring("Couldn't resolve domain name quay.io"))

		status, message = checkDomainNameResolution(
			resolutionContext(nil, []strfmt.IPv6{"2001:db8::1"}),
			domain, domain, "release image host")
		Expect(status).To(Equal(ValidationSuccess))
		Expect(message).To(ContainSubstring("Domain name resolution for the quay.io domain was successful"))
	})
})

// Covers api_tests/test_dns_server_connection.py::TestDnsServerConnection::test_static_ip_and_ip6_validation_host_dns_v4_connection.
// The API test uses a static dual-stack SNO whose resolv.conf nameserver is IPv4.
// Blocking DNS on both families fails release-domain resolution. An IPv4 answer
// alone succeeds, which is what the API test checks after removing the IPv4
// iptables block while the IPv6 block is still in place. iptables and host
// waiting stay in the API test.
//
// The API test is skipped for MGMT-15213, and isReleaseDomainResolvedCorrectly is
// commented out for the same bug. This test calls the resolution rule that function uses.
var _ = Describe("test_static_ip_and_ip6_validation_host_dns_v4_connection", func() {
	const domain = "quay.io"

	resolutionContext := func(v4 []strfmt.IPv4, v6 []strfmt.IPv6) *validationContext {
		raw, err := json.Marshal(&models.DomainResolutionResponse{
			Resolutions: []*models.DomainResolutionResponseDomain{{
				DomainName:    swag.String(domain),
				IPV4Addresses: v4,
				IPV6Addresses: v6,
			}},
		})
		Expect(err).NotTo(HaveOccurred())
		return &validationContext{
			host: &models.Host{DomainNameResolutions: string(raw)},
			inventory: &models.Inventory{
				Interfaces: []*models.Interface{{
					IPV4Addresses: []string{"192.168.127.10/24"},
					IPV6Addresses: []string{"1001:db9::10/64"},
				}},
			},
		}
	}

	It("fails while both address families are blocked and succeeds from an IPv4 answer", func() {
		status, message := checkDomainNameResolution(resolutionContext(nil, nil), domain, domain, "release image host")
		Expect(status).To(Equal(ValidationFailure))
		Expect(message).To(ContainSubstring("Couldn't resolve domain name quay.io"))

		status, message = checkDomainNameResolution(
			resolutionContext([]strfmt.IPv4{"192.168.127.1"}, nil),
			domain, domain, "release image host")
		Expect(status).To(Equal(ValidationSuccess))
		Expect(message).To(ContainSubstring("Domain name resolution for the quay.io domain was successful"))
	})
})
