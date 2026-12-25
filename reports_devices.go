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
	return r.Run[DeviceAddressWithoutDNSRow](ctx, reportDeviceAddressesWithoutDNS.ref(), nil)
}

// DevicesByLocation lists devices ordered by location.
func (r *Reports) DevicesByLocation(ctx context.Context) ([]DeviceLocationRow, error) {
	return r.Run[DeviceLocationRow](ctx, reportDevicesByLocation.ref(), nil)
}

// DeviceDNSMismatches lists device name and DNS mismatches.
func (r *Reports) DeviceDNSMismatches(ctx context.Context) ([]DeviceDNSMismatchRow, error) {
	return r.Run[DeviceDNSMismatchRow](ctx, reportDeviceDNSMismatches.ref(), nil)
}

// DevicePoEStatus returns power and port counts per device power module.
func (r *Reports) DevicePoEStatus(ctx context.Context) ([]DevicePoEStatusRow, error) {
	return r.Run[DevicePoEStatusRow](ctx, reportDevicePoEStatus.ref(), nil)
}

// DevicesMissingModelOrOS lists devices with incomplete platform inventory.
func (r *Reports) DevicesMissingModelOrOS(ctx context.Context) ([]DeviceInventoryRow, error) {
	return r.Run[DeviceInventoryRow](ctx, reportDevicesMissingModelOrOS.ref(), nil)
}

// DeviceInventory combines device and chassis-module identity information.
func (r *Reports) DeviceInventory(ctx context.Context) ([]DeviceInventoryRow, error) {
	return r.Run[DeviceInventoryRow](ctx, reportDeviceInventory.ref(), nil)
}

// DevicesWithMultipleAddresses counts interface addresses per device.
func (r *Reports) DevicesWithMultipleAddresses(ctx context.Context) ([]DeviceMultipleAddressesRow, error) {
	return r.Run[DeviceMultipleAddressesRow](ctx, reportDevicesWithMultipleAddresses.ref(), nil)
}

// SharedDeviceAddresses lists interface addresses found on multiple devices.
func (r *Reports) SharedDeviceAddresses(ctx context.Context) ([]SharedDeviceAddressRow, error) {
	return r.Run[SharedDeviceAddressRow](ctx, reportSharedDeviceAddresses.ref(), nil)
}

// RecentlyAddedDevices lists devices added within since, a PostgreSQL interval.
// An empty since uses the server's default of two months.
func (r *Reports) RecentlyAddedDevices(ctx context.Context, since string) ([]RecentlyAddedDeviceRow, error) {
	q := url.Values{}
	setString(q, "since", since)
	return r.Run[RecentlyAddedDeviceRow](ctx, reportRecentlyAddedDevices.ref(), q)
}
