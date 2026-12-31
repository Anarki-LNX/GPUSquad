package hardware

// The engine counts cards like Vulkan does. vulkaninfo shows their PCI address
// in that order.

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var vulkanField = regexp.MustCompile(`^\s*(deviceType|deviceName|pciDomain|pciBus|pciDevice|pciFunction)\s*=\s*(.*\S)`)

// driverExtra is what the driver adds to the name of a card.
var driverExtra = regexp.MustCompile(`^AMD |^NVIDIA | Series| Graphics|\s*\(.*\)$`)

// VulkanOrder returns for every card the name at the engine and the readable one.
func VulkanOrder(out []byte) (devices, names map[string]string) {
	devices, names = map[string]string{}, map[string]string{}
	number, cpu, name := 0, false, ""
	var pci [4]int
	for s := bufio.NewScanner(bytes.NewReader(out)); s.Scan(); {
		f := vulkanField.FindStringSubmatch(s.Text())
		if f == nil {
			continue
		}
		v, _ := strconv.Atoi(f[2]) // deviceType is text and handled below
		switch f[1] {
		case "deviceType":
			cpu = strings.HasSuffix(f[2], "_CPU")
		case "deviceName":
			name = driverExtra.ReplaceAllString(f[2], "")
		case "pciDomain":
			pci[0] = v
		case "pciBus":
			pci[1] = v
		case "pciDevice":
			pci[2] = v
		case "pciFunction":
			pci[3] = v
			if !cpu {
				id := fmt.Sprintf("%04x:%02x:%02x.%d", pci[0], pci[1], pci[2], pci[3])
				devices[id], names[id] = "Vulkan"+strconv.Itoa(number), name
				number++
			}
		}
	}
	return devices, names
}
