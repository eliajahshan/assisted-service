package common

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/openshift/assisted-service/models"
)

// Covers api_tests/test_disk_cleanup.py.
// Those API tests partition a disk, or put LVM on a RAID device, and then
// install. The service side of that cleanup is the set of bootable disks the
// installer is told to format. Creating the partitions with fdisk and waiting
// for the nodes to install stay in the API test.

var _ = Describe("test_partition_cleanup", func() {
	It("formats a bootable disk that already has partitions", func() {
		partitioned := &models.Disk{
			ID:             "/dev/disk/by-id/wwn-partitioned",
			Name:           "sdb",
			Path:           "/dev/sdb",
			DriveType:      models.DriveTypeHDD,
			Bootable:       true,
			PartitionTypes: "83,83",
		}
		installationMedia := &models.Disk{
			ID:                  "/dev/sr0",
			Name:                "sr0",
			DriveType:           models.DriveTypeODD,
			Removable:           true,
			IsInstallationMedia: true,
			Bootable:            true,
		}
		inventory := &models.Inventory{Disks: []*models.Disk{partitioned, installationMedia}}

		Expect(GetDisksIdentifiersToBeFormatted(inventory)).To(Equal([]string{partitioned.ID}))
	})
})

var _ = Describe("test_lvm_on_raid_cleanup", func() {
	It("formats the bootable RAID disk and leaves the LVM volume off the format list", func() {
		underlying := &models.Disk{
			ID:             "/dev/disk/by-id/wwn-raid-members",
			Name:           "sdb",
			Path:           "/dev/sdb",
			DriveType:      models.DriveTypeHDD,
			Bootable:       true,
			PartitionTypes: "83,fd,fd",
		}
		raid := &models.Disk{
			ID:        "/dev/md0",
			Name:      "md0",
			Path:      "/dev/md0",
			DriveType: models.DriveTypeRAID,
			Bootable:  true,
		}
		lvm := &models.Disk{
			ID:        "/dev/mapper/vg0-lvm0",
			Name:      "lvm0",
			Path:      "/dev/mapper/vg0-lvm0",
			DriveType: models.DriveTypeLVM,
			Holders:   "md0",
			Bootable:  true,
		}
		inventory := &models.Inventory{Disks: []*models.Disk{underlying, raid, lvm}}

		Expect(GetDisksIdentifiersToBeFormatted(inventory)).To(Equal([]string{underlying.ID, raid.ID}))
	})
})
