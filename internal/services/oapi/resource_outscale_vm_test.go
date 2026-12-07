package oapi_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/outscale/goutils/sdk/ptr"
	"github.com/outscale/osc-sdk-go/services/osc/v3"
	"github.com/outscale/osc-sdk-go/v3/pkg/options"
	"github.com/outscale/terraform-provider-outscale/internal/testacc"
	"github.com/outscale/terraform-provider-outscale/internal/utils"
)

func TestAccVM_Basic(t *testing.T) {
	var server osc.Vm

	resourceName := "outscale_vm.basic"

	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	region := fmt.Sprintf("%sa", utils.GetRegion())
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMConfigBasic(omi, testAccVmType, region, keypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), resourceName, &server),
					testAccCheckOutscaleVMAttributes(t, &server, omi),

					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
					resource.TestCheckResourceAttr(resourceName, "nested_virtualization", "false"),
				),
			},
		},
	})
}

func TestAccVM_CreateFailureKeepsState(t *testing.T) {
	resourceName := "outscale_vm.basic_tags"
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	region := utils.GetRegion()
	sgName := acctest.RandomWithPrefix("testacc-sg")
	invalidTagKey := strings.Repeat("a", 256)
	tagValue := "testacc-resource-vm"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: testacc.CreateFailureReplacementSteps(
			resourceName,
			testAccVmsConfigWithTag(omi, testAccVmType, region, invalidTagKey, tagValue, keypair, sgName),
			testAccVmsConfigWithTag(omi, testAccVmType, region, "name", tagValue, keypair, sgName),
			resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttrSet(resourceName, "id"),
				resource.TestCheckResourceAttr(resourceName, "tags.0.value", tagValue),
			),
		),
	})
}

func TestAccVM_DefaultSecurityGroup(t *testing.T) {
	var server osc.Vm

	resourceName := "outscale_vm.default_sg"
	omi := os.Getenv("OUTSCALE_IMAGEID")
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			// create without security_group_ids: assigns default sg
			{
				Config: testAccCheckOutscaleVMConfigNoSecurityGroup(omi, testAccVmType),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), resourceName, &server),
					resource.TestCheckResourceAttrSet(resourceName, "security_group_ids.#"),
				),
			},
			// set an explicit SG replacing the computed default
			{
				Config: testAccCheckOutscaleVMConfigWithExplicitSecurityGroup(omi, testAccVmType, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttrPair(resourceName, "security_group_ids.0",
						"outscale_security_group.sg_default_sg_test", "security_group_id"),
				),
			},
		},
	})
}

func testAccCheckOutscaleVMConfigNoSecurityGroup(omi, vmType string) string {
	return fmt.Sprintf(`
		resource "outscale_vm" "default_sg" {
			image_id = "%[1]s"
			vm_type  = "%[2]s"

			lifecycle { ignore_changes = [state] }
		}`, omi, vmType)
}

func testAccCheckOutscaleVMConfigWithExplicitSecurityGroup(omi, vmType, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_default_sg_test" {
			description         = "testacc explicit sg"
			security_group_name = "%[3]s"
		}

		resource "outscale_vm" "default_sg" {
			image_id           = "%[1]s"
			vm_type            = "%[2]s"
			security_group_ids = [outscale_security_group.sg_default_sg_test.security_group_id]

			lifecycle { ignore_changes = [state] }
		}`, omi, vmType, sgName)
}

func TestAccVM_uefi(t *testing.T) {
	var server osc.Vm

	resourceName := "outscale_vm.uefi"

	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	region := fmt.Sprintf("%sa", utils.GetRegion())
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMUefi(omi, testAccVmType, region, keypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), resourceName, &server),
					testAccCheckOutscaleVMAttributes(t, &server, omi),

					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "boot_mode", "uefi"),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
					resource.TestCheckResourceAttr(resourceName, "nested_virtualization", "false"),
				),
			},
		},
	})
}

func TestAccVM_Behavior_Basic(t *testing.T) {
	var server osc.Vm
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	region := fmt.Sprintf("%sa", utils.GetRegion())
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMBehaviorConfigBasic(omi, testAccVmType, region, keypair, "highest", "stop", sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), "outscale_vm.basicr1", &server),
					testAccCheckOutscaleVMAttributes(t, &server, omi),
					resource.TestCheckResourceAttr(
						"outscale_vm.basicr1", "image_id", omi),
					resource.TestCheckResourceAttr(
						"outscale_vm.basicr1", "vm_type", testAccVmType),
				),
			},
			{
				Config: testAccCheckOutscaleVMBehaviorConfigBasic(omi, testAccVmType, region, keypair, "highest", "restart", sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), "outscale_vm.basicr1", &server),
					testAccCheckOutscaleVMAttributes(t, &server, omi),
					resource.TestCheckResourceAttr(
						"outscale_vm.basicr1", "image_id", omi),
					resource.TestCheckResourceAttr(
						"outscale_vm.basicr1", "vm_type", testAccVmType),
				),
			},
		},
	})
}

func TestAccVM_ShutdownBehaviorConfiguration(t *testing.T) {
	resourceName := "outscale_vm.shutdown_behavior"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	testacc.ParallelTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMShutdownBehaviorConfiguration("stop", "stop", sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "shutdown_behavior_configuration.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "shutdown_behavior_configuration.0.guest_action", "stop"),
					resource.TestCheckResourceAttr(resourceName, "shutdown_behavior_configuration.0.host_action", "stop"),
				),
			},
			{
				Config: testAccCheckOutscaleVMShutdownBehaviorConfiguration("terminate", "restart", sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "shutdown_behavior_configuration.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "shutdown_behavior_configuration.0.guest_action", "terminate"),
					resource.TestCheckResourceAttr(resourceName, "shutdown_behavior_configuration.0.host_action", "restart"),
				),
			},
		},
	})
}

func TestAccVM_importBasic(t *testing.T) {
	var (
		server       osc.Vm
		resourceName = "outscale_vm.basic_import"
		omi          = os.Getenv("OUTSCALE_IMAGEID")
		keypair      = "terraform-basic"
		region       = fmt.Sprintf("%sa", utils.GetRegion())
		sgName       = acctest.RandomWithPrefix("testacc-sg")
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMConfigImport(omi, testAccVmType, region, keypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), resourceName, &server),
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
					resource.TestCheckResourceAttr(resourceName, "keypair_name", keypair),
					resource.TestCheckResourceAttr(resourceName, "placement_subregion_name", region),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "1"),
				),
			},
			testacc.ImportStep(resourceName, "private_ips", "request_id"),
		},
	})
}

func TestAccNet_VM_withNicAttached(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	resourceName := "outscale_vm.basicNicAt"
	sgName1 := acctest.RandomWithPrefix("testacc-sg")
	sgName2 := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMConfigBasicWithNicAttached(omi, testAccVmType, utils.GetRegion(), keypair, sgName1, sgName2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
				),
			},
		},
	})
}

func TestAccVM_withTags(t *testing.T) {
	var server osc.Vm
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	tagsValue := "test_tags1"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccVmsConfigUpdateOAPIVMTags(omi, testAccVmType, utils.GetRegion(), tagsValue, keypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), "outscale_vm.basic_tags", &server),
					testAccCheckOutscaleVMAttributes(t, &server, omi),
					resource.TestCheckResourceAttr(
						"outscale_vm.basic_tags", "image_id", omi),
					resource.TestCheckResourceAttr(
						"outscale_vm.basic_tags", "vm_type", testAccVmType),
				),
			},
		},
	})
}

func TestAccNet_VM_withNics(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	resourceName := "outscale_vm.basic_with_nic"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMConfigBasicWithNics(omi, testAccVmType, keypair, utils.GetRegion(), sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
				),
			},
		},
	})
}

func TestAccVM_UpdateKeypair(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	region := utils.GetRegion()
	resourceName := "outscale_vm.basic"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	existingKeypair := "terraform-basic"
	generatedKeypair := acctest.RandomWithPrefix("testacc-keypair")

	var before osc.Vm
	var after osc.Vm

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccVmsConfigUpdateOAPIVMKey(omi, testAccVmType, region, generatedKeypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), resourceName, &before),
					testAccCheckOutscaleVMAttributes(t, &before, omi),
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
				),
			},
			{
				Config: testAccVmsConfigUpdateOAPIVMKey2(omi, testAccVmType, region, generatedKeypair, existingKeypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOutscaleVMExists(t.Context(), resourceName, &after),
					testAccCheckOAPIVMNotRecreated(t, &before, &after),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
				),
			},
		},
	})
}

func TestAccNet_VM_WithSubnet(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	resourceName := "outscale_vm.basic"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMConfigWithSubnet(omi, testAccVmType, utils.GetRegion(), keypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
				),
			},
		},
	})
}

func TestAccVM_UpdateDeletionProtection(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	vmType := testAccVmType
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleDeletionProtectionUpdateBasic(omi, keypair, vmType, true, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("outscale_vm.outscale_vm1", "deletion_protection", "true"),
				),
			},
			{
				Config: testAccCheckOutscaleDeletionProtectionUpdateBasic(omi, keypair, vmType, false, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("outscale_vm.outscale_vm1", "deletion_protection", "false"),
				),
			},
		},
	})
}

func TestAccVM_UpdateTags(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	tagsValue := "test_tags1"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	// TODO: check tags
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOutscaleVMDestroy(t.Context()),
		Steps: []resource.TestStep{
			{
				Config: testAccVmsConfigUpdateOAPIVMTags(omi, testAccVmType, utils.GetRegion(), tagsValue, keypair, sgName),
			},
			{
				Config: testAccVmsConfigUpdateOAPIVMTags(omi, testAccVmType, utils.GetRegion(), "Terraform-VM2", keypair, sgName),
			},
		},
	})
}

func TestAccNet_WithVM_PublicIp_Link(t *testing.T) {
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	vmType := testAccVmType
	resourceName := "outscale_vm.outscale_vmnet"
	sgName := acctest.RandomWithPrefix("testacc-sg")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMConfigWithNet(omi, vmType, utils.GetRegion(), keypair, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", vmType),
				),
			},
		},
	})
}

func TestAccVM_multiBlockDeviceMapping(t *testing.T) {
	var vmID string
	omi := os.Getenv("OUTSCALE_IMAGEID")
	keypair := "terraform-basic"
	resourceName := "outscale_vm.outscale_vm"
	sgName := acctest.RandomWithPrefix("testacc-vm")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testacc.ProtoV6ProviderFactories(),

		Steps: []resource.TestStep{
			{
				Config: testAccCheckOutscaleVMWithMultiBlockDeviceMapping(utils.GetRegion(), omi, keypair, testAccVmType, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "image_id", omi),
					resource.TestCheckResourceAttr(resourceName, "vm_type", testAccVmType),
					resource.TestCheckResourceAttrWith(resourceName, "vm_id", func(value string) error {
						vmID = value
						return nil
					}),
				),
			},
			{
				Config: testAccCheckOutscaleVMWithMultiBlockDeviceMappingUpdate(utils.GetRegion(), omi, keypair, testAccVmType, sgName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(resourceName, "vm_id", func(value string) error {
						if value != vmID {
							return fmt.Errorf("vm_id changed from %s to %s, resource was replaced instead of updated", vmID, value)
						}
						return nil
					}),
				),
			},
		},
	})
}

func testAccCheckOutscaleVMWithMultiBlockDeviceMapping(region, omi, keypair, vmType, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_volume" "example" {
			subregion_name = "%[1]sa"
			size           = 1
		}

		resource "outscale_snapshot" "snapshot" {
			volume_id = outscale_volume.example.id
		}

		resource "outscale_security_group" "sg_device" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[5]s"
		}

		resource "outscale_vm" "outscale_vm" {
			image_id     = "%[2]s"
			vm_type      = "%[4]s"
			keypair_name = "%[3]s"
			security_group_ids = [outscale_security_group.sg_device.security_group_id]

			block_device_mappings {
				device_name = "/dev/sda1" # resizing bootdisk volume
				bsu {
					volume_size           = 100
					volume_type           = "standard"
					delete_on_vm_deletion = true
				}
			}

			block_device_mappings {
				device_name = "/dev/sdb"
				bsu {
					volume_size           = 30
					volume_type           = "gp2"
					snapshot_id           = outscale_snapshot.snapshot.id
					delete_on_vm_deletion = false
					tags {
						key           = "name"
						value         = "bsu-tags-gp2"
					}
				}
			}

			block_device_mappings {
				device_name = "/dev/sdc"
				bsu {
					volume_size = 100
					volume_type = "gp2"
					snapshot_id = outscale_snapshot.snapshot.id
					delete_on_vm_deletion = true
				}
			}

			tags {
				key   = "name"
				value = "VM with multiple Block Device Mappings"
			}

			lifecycle { ignore_changes = [state] }
		}
	`, region, omi, keypair, vmType, sgName)
}

func testAccCheckOutscaleVMWithMultiBlockDeviceMappingUpdate(region, omi, keypair, vmType, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_volume" "example" {
			subregion_name = "%[1]sa"
			size           = 1
		}

		resource "outscale_snapshot" "snapshot" {
			volume_id = outscale_volume.example.id
		}

		resource "outscale_security_group" "sg_device" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[5]s"
		}

		resource "outscale_vm" "outscale_vm" {
			image_id     = "%[2]s"
			vm_type      = "%[4]s"
			keypair_name = "%[3]s"
			security_group_ids = [outscale_security_group.sg_device.security_group_id]

			block_device_mappings {
				device_name = "/dev/sda1" # resizing bootdisk volume
				bsu {
					volume_size           = 110
					volume_type           = "gp2"
					delete_on_vm_deletion = true
				}
			}

			block_device_mappings {
				device_name = "/dev/sdb"
				bsu {
					volume_size           = 30
					volume_type           = "io1"
					iops                = 1000
					snapshot_id           = outscale_snapshot.snapshot.id
					delete_on_vm_deletion = false
					tags {
						key           = "name"
						value         = "bsu-tags-gp2"
					}
				}
			}

			block_device_mappings {
				device_name = "/dev/sdc"
				bsu {
					volume_size = 100
					volume_type = "gp2"
					snapshot_id = outscale_snapshot.snapshot.id
					delete_on_vm_deletion = false
				}
			}

			tags {
				key   = "name"
				value = "VM with multiple Block Device Mappings"
			}

			lifecycle { ignore_changes = [state] }
		}
	`, region, omi, keypair, vmType, sgName)
}

func testAccCheckOutscaleDeletionProtectionUpdateBasic(omi, keypair, vmType string, deletionProtection bool, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_protection" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[5]s"
		}

		resource "outscale_vm" "outscale_vm1" {
			image_id            = "%[1]s"
			vm_type             = "%[3]s"
			keypair_name        = "%[2]s"
			deletion_protection = %[4]t
			security_group_ids = [outscale_security_group.sg_protection.security_group_id]

			lifecycle { ignore_changes = [state] }
		}
	`, omi, keypair, vmType, deletionProtection, sgName)
}

// TODO: check if is needed
// func testAccCheckOAPIVMSecurityGroupsUpdated(t *testing.T, before, after *osc.Vm) resource.TestCheckFunc {
// 	return func(s *terraform.State) error {
// 		log.Printf("[DEBUG] ATTRS: %+v, %+v", before.GetSecurityGroups(), after.GetSecurityGroups())
// 		if len(after.GetSecurityGroups()) > 0 && len(before.GetSecurityGroups()) > 0 {
// 			expectedSecurityGroup := after.GetSecurityGroups()[0].GetSecurityGroupId()
// 			for i := range before.GetSecurityGroups() {
// 				assertNotEqual(t, before.GetSecurityGroups()[i].GetSecurityGroupId(), expectedSecurityGroup,
// 					"Outscale VM SecurityGroupId Either not found or are the same.")
// 			}
// 		}
// 		return nil
// 	}
// }

func getVMsFilterByVMID(vmID string) *osc.FiltersVm {
	return &osc.FiltersVm{
		VmIds: &[]string{vmID},
	}
}

func testAccCheckOAPIVMNotRecreated(t *testing.T, before, after *osc.Vm) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		assertEqual(t, before.VmId, after.VmId, "Outscale VM IDs have changed.")
		return nil
	}
}

func testAccCheckOutscaleVMDestroy(ctx context.Context) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client := testacc.ConfiguredClient.OSC

		for _, rs := range s.RootModule().Resources {
			if rs.Type != "outscale_vm" {
				continue
			}

			resp, err := client.ReadVms(ctx, osc.ReadVmsRequest{
				Filters: getVMsFilterByVMID(rs.Primary.ID),
			}, options.WithRetryTimeout(DefaultTimeout))
			if err != nil {
				return err
			}
			for _, i := range ptr.From(resp.Vms) {
				if i.State != "" && i.State != "terminated" {
					return fmt.Errorf("found running instance: %s", i.VmId)
				}
			}

			// Verify the error is what we want
			return err
		}
		return nil
	}
}

func testAccCheckOutscaleVMExists(ctx context.Context, n string, i *osc.Vm) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no id is set")
		}
		client := testacc.ConfiguredClient.OSC
		resp, err := client.ReadVms(ctx, osc.ReadVmsRequest{
			Filters: getVMsFilterByVMID(rs.Primary.ID),
		}, options.WithRetryTimeout(DefaultTimeout))
		if err != nil {
			return err
		}

		if resp.Vms == nil {
			return fmt.Errorf("vms not found")
		}

		if len(ptr.From(resp.Vms)) > 0 {
			*i = (*resp.Vms)[0]
			return nil
		}
		return fmt.Errorf("vms not found")
	}
}

func testAccCheckOutscaleVMAttributes(t *testing.T, server *osc.Vm, omi string) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		assertEqual(t, omi, server.ImageId, "Bad image_id.")
		return nil
	}
}

func testAccCheckOutscaleVMUefi(omi, vmType, region, keypair, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_vm_uefi" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[5]s"
		}

		resource "outscale_vm" "uefi" {
			image_id                 = "%[1]s"
			vm_type                  = "%[2]s"
			keypair_name             = "%[4]s"
			placement_subregion_name = "%[3]s"
			security_group_ids = [outscale_security_group.sg_vm_uefi.security_group_id]
			boot_mode = "uefi"
			tpm_enabled = true
			tags {
				key   = "name"
				value = "terraform_vm_uefi"
			}

			lifecycle { ignore_changes = [state] }
		}`, omi, vmType, region, keypair, sgName)
}

func testAccCheckOutscaleVMConfigBasic(omi, vmType, region, keypair, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_basicVvm" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[5]s"
		}
		resource "outscale_vm" "basic" {
			image_id                 = "%[1]s"
			vm_type                  = "%[2]s"
			keypair_name             = "%[4]s"
			placement_subregion_name = "%[3]s"
			security_group_ids = [outscale_security_group.sg_basicVvm.security_group_id]
			tags {
				key   = "name"
				value = "Terraform-VM"
			}

			lifecycle { ignore_changes = [state] }
		}`, omi, vmType, region, keypair, sgName)
}

func testAccCheckOutscaleVMConfigImport(omi, vmType, region, keypair, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_import_vm" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[5]s"
		}
		resource "outscale_vm" "basic_import" {
			image_id                 = "%[1]s"
			vm_type                  = "%[2]s"
			keypair_name	         = "%[4]s"
			placement_subregion_name = "%[3]s"
			security_group_ids = [outscale_security_group.sg_import_vm.security_group_id]

			tags {
				key   = "name"
				value = "Terraform-VM-import"
			}

			lifecycle { ignore_changes = [state] }
			}`, omi, vmType, region, keypair, sgName)
}

func testAccCheckOutscaleVMConfigBasicWithNicAttached(omi, vmType, region, keypair, sgName1, sgName2 string) string {
	return fmt.Sprintf(`
		resource "outscale_net" "outscale_net" {
			ip_range = "10.0.0.0/16"

			tags {
				key = "Name"
				value = "testacc-vm-rs"
			}
		}

		resource "outscale_subnet" "outscale_subnet" {
			net_id              = outscale_net.outscale_net.net_id
			ip_range            = "10.0.0.0/24"
			subregion_name      = "%[3]sa"
		}
		resource "outscale_security_group" "security_group7" {
			description         = "test vm with nic"
			security_group_name = "%[5]s"
			net_id              = outscale_net.outscale_net.net_id
		}

		resource "outscale_security_group" "outscale_security_group8" {
			description         = "test vm with nic"
			security_group_name = "%[6]s"
			net_id              = outscale_net.outscale_net.net_id
		}

		resource "outscale_nic" "outscale_nic5" {
			subnet_id = outscale_subnet.outscale_subnet.subnet_id
			security_group_ids = [outscale_security_group.security_group7.security_group_id]
		}

		resource "outscale_vm" "basicNicAt" {
			image_id	         = "%[1]s"
			vm_type                  = "%[2]s"
			keypair_name	         = "%[4]s"

			nics {
				subnet_id = outscale_subnet.outscale_subnet.subnet_id
				security_group_ids = [outscale_security_group.outscale_security_group8.security_group_id]
				private_ips  {
					  private_ip ="10.0.0.123"
					  is_primary = true
				 }
				device_number = 0
				delete_on_vm_deletion = true
			}

			nics {
				nic_id = outscale_nic.outscale_nic5.nic_id
				device_number = 1
			}

			lifecycle { ignore_changes = [state] }

		}`, omi, vmType, region, keypair, sgName1, sgName2)
}

func testAccCheckOutscaleVMConfigBasicWithNics(omi, vmType, keypair, region, sgName string) string {
	return fmt.Sprintf(`
	  resource "outscale_net" "outscale_net" {
		ip_range = "10.0.0.0/16"
	  }

	  resource "outscale_subnet" "outscale_subnet" {
		net_id         = outscale_net.outscale_net.net_id
		ip_range       = "10.0.0.0/24"
		subregion_name = "%[4]sa"
	  }

	  resource "outscale_security_group" "outscale_security_group" {
		description         = "test vm with nic"
		security_group_name = "%[5]s"
		net_id              = outscale_net.outscale_net.net_id
	  }

	  resource "outscale_vm" "basic_with_nic" {
		image_id     = "%[1]s"
		vm_type      = "%[2]s"
		keypair_name = "%[3]s"

		primary_nic {
		  device_number = 0
		  subnet_id = outscale_subnet.outscale_subnet.subnet_id
                  delete_on_vm_deletion = true
		  security_group_ids = [outscale_security_group.outscale_security_group.security_group_id]

		  private_ips {
			private_ip = "10.0.0.123"
			is_primary = true
		  }

		  private_ips {
			private_ip = "10.0.0.124"
			is_primary = false
		  }
		}

		lifecycle { ignore_changes = [state] }
	  }`, omi, vmType, keypair, region, sgName)
}

func testAccVmsConfigUpdateOAPIVMKey(omi, vmType, region, keypairName, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_keypair" "keypair01" {
			keypair_name = "%[4]s"
		}

		resource "outscale_security_group" "sg_keypair" {
			security_group_name = "%[5]s"
			description         = "Used in the terraform acceptance tests"

			tags {
				key   = "Name"
				value = "tf-acc-test"
			}
		}

		resource "outscale_vm" "basic" {
			image_id                 = "%[1]s"
			vm_type                  = "%[2]s"
			security_group_ids       = [outscale_security_group.sg_keypair.security_group_id]
			placement_subregion_name = "%[3]sb"

			lifecycle { ignore_changes = [state] }
		}
	`, omi, vmType, region, keypairName, sgName)
}

func testAccVmsConfigUpdateOAPIVMKey2(omi, vmType, region, keypair, newKeypair, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_keypair" "keypair01" {
			keypair_name = "%[4]s"
		}

		resource "outscale_security_group" "sg_keypair" {
			security_group_name = "%[6]s"
			description         = "Used in the terraform acceptance tests"

			tags {
				key   = "Name"
				value = "tf-acc-test"
			}
		}

		resource "outscale_vm" "basic" {
			image_id                 = "%[1]s"
			vm_type                  = "%[2]s"
			keypair_name             = "%[5]s"
			security_group_ids       = [outscale_security_group.sg_keypair.security_group_id]
			placement_subregion_name = "%[3]sb"

			lifecycle { ignore_changes = [state] }
		}
	`, omi, vmType, region, keypair, newKeypair, sgName)
}

func testAccVmsConfigUpdateOAPIVMTags(omi, vmType, region, value, keypair, sgName string) string {
	return testAccVmsConfigWithTag(omi, vmType, region, "name", value, keypair, sgName)
}

func testAccVmsConfigWithTag(omi, vmType, region, tagKey, tagValue, keypair, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_tags_vm" {
			description                  = "testAcc Terraform security group"
			security_group_name          = %q
		}
		resource "outscale_vm" "basic_tags" {
			image_id                 = %q
			vm_type                  = %q
			keypair_name             = %q
			placement_subregion_name = %q
			security_group_ids = [outscale_security_group.sg_tags_vm.security_group_id]

			tags {
				key   = %q
				value = %q
			}

			lifecycle { ignore_changes = [state] }
		}
	`, sgName, omi, vmType, keypair, region+"a", tagKey, tagValue)
}

func testAccCheckOutscaleVMConfigWithSubnet(omi, vmType, region, keypair, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_net" "outscale_net" {
			ip_range = "10.0.0.0/16"

			tags {
				key = "Name"
				value = "testacc-vm-rs"
			}
		}

	  resource "outscale_subnet" "outscale_subnet" {
			subregion_name = "%[3]sa"
			ip_range       = "10.0.0.0/16"
			net_id         = outscale_net.outscale_net.net_id
	  }

	  resource "outscale_security_group" "outscale_security_group" {
			description         = "test group"
			security_group_name = "%[5]s"
			net_id              = outscale_net.outscale_net.net_id
	  }

	  resource "outscale_vm" "basic" {
			image_id                 = "%[1]s"
			vm_type                  = "%[2]s"
			keypair_name             = "%[4]s"
			security_group_ids       = [outscale_security_group.outscale_security_group.security_group_id]
			subnet_id                = outscale_subnet.outscale_subnet.subnet_id
			placement_subregion_name = "%[3]sa"
			placement_tenancy        = "default"

			lifecycle { ignore_changes = [state] }
	  }
	`, omi, vmType, region, keypair, sgName)
}

func testAccCheckOutscaleVMConfigWithNet(omi, vmType, region, keypair, sgName string) string {
	return fmt.Sprintf(`
	resource "outscale_net" "outscale_net" {
		ip_range = "10.0.0.0/16"

		tags  {
			key   = "name"
			value = "Terraform_net"
		}
	}
	resource "outscale_subnet" "outscale_subnet" {
		net_id         = outscale_net.outscale_net.net_id
		ip_range       = "10.0.0.0/24"
		subregion_name = "%[3]sa"

		tags {
			key   = "name"
			value = "Terraform_subnet"
		}
	}

	resource "outscale_security_group" "outscale_sg" {
		description         = "sg for terraform tests"
		security_group_name = "%[5]s"
		net_id              = outscale_net.outscale_net.net_id
	}

	resource "outscale_internet_service" "outscale_internet_service" {
                depends_on = [outscale_net.outscale_net]
        }

	resource "outscale_route_table" "outscale_route_table" {
		net_id = outscale_net.outscale_net.net_id
		tags {
			key   = "name"
			value = "Terraform_RT"
		}
	}

	resource "outscale_route_table_link" "outscale_route_table_link" {
		route_table_id  = outscale_route_table.outscale_route_table.route_table_id
		subnet_id       = outscale_subnet.outscale_subnet.subnet_id
	}

	resource "outscale_internet_service_link" "outscale_internet_service_link" {
		internet_service_id = outscale_internet_service.outscale_internet_service.internet_service_id
		net_id              = outscale_net.outscale_net.net_id
	}

	resource "outscale_route" "outscale_route" {
		gateway_id           = outscale_internet_service.outscale_internet_service.internet_service_id
		destination_ip_range = "0.0.0.0/0"
		route_table_id       = outscale_route_table.outscale_route_table.route_table_id
	}
	resource "outscale_vm" "outscale_vmnet" {
		image_id           = "%[1]s"
		vm_type            = "%[2]s"
		keypair_name       = "%[4]s"
		security_group_ids = [outscale_security_group.outscale_sg.security_group_id]
		subnet_id          = outscale_subnet.outscale_subnet.subnet_id

		lifecycle { ignore_changes = [state] }
	}

	resource "outscale_public_ip" "outscale_public_ip" {}

	resource "outscale_public_ip_link" "outscale_public_ip_link" {
		vm_id     = outscale_vm.outscale_vmnet.vm_id
		public_ip = outscale_public_ip.outscale_public_ip.public_ip
	}
	`, omi, vmType, region, keypair, sgName)
}

func assertEqual(t *testing.T, a any, b any, message string) {
	t.Helper()
	if a != b {
		t.Fatalf(message+"Expected: %s, actual: %s", a, b)
	}
}

func testAccCheckOutscaleVMBehaviorConfigBasic(omi, vmType, region, keypair, performance, vmBehavior, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_behavior_vm" {
			description                  = "testAcc Terraform security group"
			security_group_name          = "%[7]s"
		}
		resource "outscale_vm" "basicr1" {
			image_id                       = "%[1]s"
			vm_type                        = "%[2]s"
			keypair_name	               = "%[4]s"
			placement_subregion_name       = "%[3]s"
			vm_initiated_shutdown_behavior = "%[6]s"
			performance	               = "%[5]s"
			security_group_ids = [outscale_security_group.sg_behavior_vm.security_group_id]

			tags {
				key   = "name"
				value = "Terraform-VM"
			}

			lifecycle { ignore_changes = [state] }
			}`, omi, vmType, region, keypair, performance, vmBehavior, sgName)
}

func testAccCheckOutscaleVMShutdownBehaviorConfiguration(guestAction, hostAction, sgName string) string {
	return fmt.Sprintf(`
		resource "outscale_security_group" "sg_shutdown_behavior_vm" {
			description         = "testacc-shutdown-behavior-configuration"
			security_group_name = %q
		}

		resource "outscale_vm" "shutdown_behavior" {
			image_id                 = var.image_id
			vm_type                  = var.vm_type
			keypair_name              = var.keypair_name
			placement_subregion_name  = "${var.region}a"
			performance               = "highest"
			security_group_ids        = [outscale_security_group.sg_shutdown_behavior_vm.id]

			shutdown_behavior_configuration {
				guest_action = %q
				host_action  = %q
			}

			lifecycle { ignore_changes = [state] }
		}`, sgName, guestAction, hostAction)
}
