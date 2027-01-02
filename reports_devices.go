package netdisco

import (
	"context"
	"net/url"
)

// DeviceAddressWithoutDNSRow identifies a device interface without a DNS entry.
type DeviceAddressWithoutDNSRow struct {
	IP       string  `json:"ip"`
	DNS      *string `json:"dns"`
	Name     *string `json:"name"`
	Location *string `json:"location"`
	Contact  *string `json:"contact"`
	Alias    string  `json:"alias"`
}

// DeviceLocationRow is a device's location and platform inventory.
type DeviceLocationRow struct {
	IP       string  `json:"ip"`
	DNS      *string `json:"dns"`
	Name     *string `json:"name"`
	Location *string `json:"location"`
	Vendor   *string `json:"vendor"`
	Model    *string `json:"model"`
}

// DeviceDNSMismatchRow identifies a device whose name disagrees with DNS.
type DeviceDNSMismatchRow struct {
	IP       string  `json:"ip"`
	DNS      *string `json:"dns"`
	Name     *string `json:"name"`
	Location *string `json:"location"`
	Contact  *string `json:"contact"`
}

// DevicePoEStatusRow combines a power module's status with device inventory.
type DevicePoEStatusRow struct {
	DevicePowerModule
	DNS      *string `json:"dns"`
	Name     *string `json:"name"`
	Model    *string `json:"model"`
	Location *string `json:"location"`
}

// DeviceInventoryRow combines device and chassis-module observations.
// SNMPClass is returned only by DevicesMissingModelOrOS.
type DeviceInventoryRow struct {
	DeviceName    *string `json:"device_name"`
	DeviceDetails *string `json:"device_details"`
	IP            string  `json:"ip"`
	Location      *string `json:"location"`
	Model         *string `json:"model"`
	Serial        *string `json:"serial"`
	Vendor        *string `json:"vendor"`
	OS            *string `json:"os"`
	Version       *string `json:"version"`
	SNMPClass     *string `json:"snmp_class"`
}

// DeviceMultipleAddressesRow counts a device's interface addresses.
type DeviceMultipleAddressesRow struct {
	IP         string  `json:"ip"`
	DeviceName string  `json:"devname"`
	Count      int64   `json:"count"`
	Contact    *string `json:"contact"`
	Location   *string `json:"location"`
}

// SharedDeviceAddressRow counts devices sharing one interface address.
type SharedDeviceAddressRow struct {
	Alias string `json:"alias"`
	Count int64  `json:"count"`
}

// RecentlyAddedDeviceRow is inventory for a recently created device record.
type RecentlyAddedDeviceRow struct {
	IP         string  `json:"ip"`
	DeviceName string  `json:"devname"`
	Model      *string `json:"model"`
	Vendor     *string `json:"vendor"`
	Creation   *string `json:"creation"`
	OS         *string `json:"os"`
	OSVersion  *string `json:"os_ver"`
	Location   *string `json:"location"`
	Contact    *string `json:"contact"`
	Serial     *string `json:"serial"`
}

// DeviceAddressesWithoutDNS lists device interface addresses without DNS names.
func (r *Reports) DeviceAddressesWithoutDNS(ctx context.Context) ([]DeviceAddressWithoutDNSRow, error) {
	return r.checked(ctx, reportDeviceAddressesWithoutDNS, nil, func(row *DeviceAddressWithoutDNSRow) bool {
		return validDeviceIP(row.IP) && validDeviceIP(row.Alias)
	})
}

// DevicesByLocation lists devices ordered by location.
func (r *Reports) DevicesByLocation(ctx context.Context) ([]DeviceLocationRow, error) {
	return r.checked(ctx, reportDevicesByLocation, nil, func(row *DeviceLocationRow) bool {
		return validDeviceIP(row.IP)
	})
}

// DeviceDNSMismatches lists device name and DNS mismatches.
func (r *Reports) DeviceDNSMismatches(ctx context.Context) ([]DeviceDNSMismatchRow, error) {
	return r.checked(ctx, reportDeviceDNSMismatches, nil, func(row *DeviceDNSMismatchRow) bool {
		return validDeviceIP(row.IP)
	})
}

// DevicePoEStatus returns power and port counts per device power module.
func (r *Reports) DevicePoEStatus(ctx context.Context) ([]DevicePoEStatusRow, error) {
	type wire struct {
		DevicePoEStatusRow
		Module *int64 `json:"module"`
	}
	return r.project(ctx, reportDevicePoEStatus, nil, func(v wire) (DevicePoEStatusRow, error) {
		if !validDeviceIP(v.IP) {
			return DevicePoEStatusRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.Module) {
			return DevicePoEStatusRow{}, invalidResponse("missing or negative report measurement")
		}
		for _, n := range []*int64{v.CapablePorts, v.PoweredPorts, v.DisabledPorts, v.ErroredPorts} {
			if n != nil && *n < 0 {
				return DevicePoEStatusRow{}, invalidResponse("negative PoE port count")
			}
		}
		out := v.DevicePoEStatusRow
		out.Module = *v.Module
		return out, nil
	})
}

// DevicesMissingModelOrOS lists devices with incomplete platform inventory.
func (r *Reports) DevicesMissingModelOrOS(ctx context.Context) ([]DeviceInventoryRow, error) {
	return r.checked(ctx, reportDevicesMissingModelOrOS, nil, func(row *DeviceInventoryRow) bool {
		return validDeviceIP(row.IP)
	})
}

// DeviceInventory combines device and chassis-module identity information.
func (r *Reports) DeviceInventory(ctx context.Context) ([]DeviceInventoryRow, error) {
	return r.checked(ctx, reportDeviceInventory, nil, func(row *DeviceInventoryRow) bool {
		return validDeviceIP(row.IP)
	})
}

// DevicesWithMultipleAddresses counts interface addresses per device.
func (r *Reports) DevicesWithMultipleAddresses(ctx context.Context) ([]DeviceMultipleAddressesRow, error) {
	type wire struct {
		DeviceMultipleAddressesRow
		Count *int64 `json:"count"`
	}
	return r.project(ctx, reportDevicesWithMultipleAddresses, nil, func(v wire) (DeviceMultipleAddressesRow, error) {
		if !validDeviceIP(v.IP) {
			return DeviceMultipleAddressesRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.Count) {
			return DeviceMultipleAddressesRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.DeviceMultipleAddressesRow
		out.Count = *v.Count
		return out, nil
	})
}

// SharedDeviceAddresses lists interface addresses found on multiple devices.
func (r *Reports) SharedDeviceAddresses(ctx context.Context) ([]SharedDeviceAddressRow, error) {
	type wire struct {
		SharedDeviceAddressRow
		Count *int64 `json:"count"`
	}
	return r.project(ctx, reportSharedDeviceAddresses, nil, func(v wire) (SharedDeviceAddressRow, error) {
		if !validDeviceIP(v.Alias) {
			return SharedDeviceAddressRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.Count) {
			return SharedDeviceAddressRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.SharedDeviceAddressRow
		out.Count = *v.Count
		return out, nil
	})
}

// RecentlyAddedDevices lists devices added within since, a PostgreSQL interval.
// An empty since uses the server's default of two months.
func (r *Reports) RecentlyAddedDevices(ctx context.Context, since string) ([]RecentlyAddedDeviceRow, error) {
	q := url.Values{}
	if since != "" && !reportTerm(since) {
		return nil, invalidArgument("invalid report interval")
	}
	setString(q, "since", since)
	return r.checked(ctx, reportRecentlyAddedDevices, q, func(row *RecentlyAddedDeviceRow) bool {
		return validDeviceIP(row.IP)
	})
}
