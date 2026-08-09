// Package cloudflare provides a Cloudflare DNS client implementation for the DDNS service.
// It interacts with the Cloudflare API to manage DNS A and AAAA records for dynamic DNS updates.
package cloudflare

import (
	"context"
	"fmt"
	"net"

	"github.com/cloudflare/cloudflare-go/v6"
	"github.com/cloudflare/cloudflare-go/v6/dns"
	"github.com/cloudflare/cloudflare-go/v6/zones"
	"go.uber.org/fx"

	"github.com/titan-cloud-net/ddns/pkg/ddns"
)

// client implements the ddns.Client interface using the Cloudflare API
type client struct {
	zoneID   *string // Cloudflare zone ID, populated during startup
	zoneName string  // Cloudflare zone name (e.g. "example.com"), also the apex record's Name
	*cloudflare.Client
}

// NewClient creates a new Cloudflare DNS client
func NewClient() ddns.Client {
	return &client{Client: cloudflare.NewClient()}
}

// Invoke initializes the Cloudflare client with the zone ID during application startup
// It registers a lifecycle hook to fetch the zone ID from the Cloudflare API before
// the DDNS service begins monitoring and updating DNS records
func Invoke(lifecycle fx.Lifecycle, dc ddns.Client, cfg ddns.Config) {
	lifecycle.Append(fx.StartHook(func(ctx context.Context) (err error) {
		if client, ok := dc.(*client); ok {
			client.zoneName = cfg.ZoneName
			// Initialize the zone ID before the service begins
			client.zoneID, err = client.findZoneID(ctx, cfg.ZoneName)
		}
		return
	}))
}

// GetCurrentIPv4 retrieves the current IPv4 address from the Cloudflare DNS A record
// It returns the IP address, record ID, and any error encountered during the lookup
func (c *client) GetCurrentIPv4(ctx context.Context) (ip net.IP, recordID string, err error) {
	// Query Cloudflare API for A records in the specified zone
	res, err := c.DNS.Records.List(ctx,
		dns.RecordListParams{
			ZoneID: cloudflare.F(*c.zoneID),
			Type:   cloudflare.F(dns.RecordListParamsTypeA),
			Name:   cloudflare.F(dns.RecordListParamsName{Exact: cloudflare.F(c.zoneName)})})
	if err != nil {
		err = fmt.Errorf("failed to find A record IP: %w", err)
		return
	}

	if len(res.Result) != 0 {
		ipv4 := net.ParseIP(res.Result[0].Content).To4()
		if ipv4 != nil {
			ip = ipv4
		}
		recordID = res.Result[0].ID
	}
	return
}

// SetARecordIP updates the DNS A record with the specified IP address, creating it
// at the zone apex ("@") if it doesn't exist yet
func (c *client) SetARecordIP(ctx context.Context, ip net.IP, recordID string) (err error) {
	if recordID == "" {
		_, err = c.DNS.Records.New(ctx, dns.RecordNewParams{
			ZoneID: cloudflare.F(*c.zoneID),
			Body: dns.ARecordParam{
				Name:    cloudflare.F("@"),
				TTL:     cloudflare.F(dns.TTL1),
				Type:    cloudflare.F(dns.ARecordTypeA),
				Content: cloudflare.F(ip.To4().String()),
			}})
		if err != nil {
			err = fmt.Errorf("failed to create DNS A record: %w", err)
		}
		return
	}

	_, err = c.DNS.Records.Edit(ctx, recordID,
		dns.RecordEditParams{
			ZoneID: cloudflare.F(*c.zoneID),
			Body:   dns.ARecordParam{Content: cloudflare.F(ip.To4().String())}})
	if err != nil {
		err = fmt.Errorf("failed to edit DNS A record: %s", err)
	}
	return
}

// GetCurrentIPv6 retrieves the current IPv6 address from the Cloudflare DNS AAAA record
// It returns the IP address, record ID, and any error encountered during the lookup
func (c *client) GetCurrentIPv6(ctx context.Context) (ip net.IP, recordID string, err error) {
	// Query Cloudflare API for AAAA records in the specified zone
	res, err := c.DNS.Records.List(ctx,
		dns.RecordListParams{
			ZoneID: cloudflare.F(*c.zoneID),
			Type:   cloudflare.F(dns.RecordListParamsTypeAAAA),
			Name:   cloudflare.F(dns.RecordListParamsName{Exact: cloudflare.F(c.zoneName)})})
	if err != nil {
		err = fmt.Errorf("failed to find AAAA record IP: %w", err)
		return
	}

	if len(res.Result) != 0 {
		ipv6 := net.ParseIP(res.Result[0].Content).To16()
		if ipv6 != nil {
			ip = ipv6
		}
		recordID = res.Result[0].ID
	}
	return
}

// SetAAAARecordIP updates the DNS AAAA record with the specified IP address, creating
// it at the zone apex ("@") if it doesn't exist yet
func (c *client) SetAAAARecordIP(ctx context.Context, ip net.IP, recordID string) (err error) {
	if recordID == "" {
		_, err = c.DNS.Records.New(ctx, dns.RecordNewParams{
			ZoneID: cloudflare.F(*c.zoneID),
			Body: dns.AAAARecordParam{
				Name:    cloudflare.F("@"),
				TTL:     cloudflare.F(dns.TTL1),
				Type:    cloudflare.F(dns.AAAARecordTypeAAAA),
				Content: cloudflare.F(ip.To16().String()),
			}})
		if err != nil {
			err = fmt.Errorf("failed to create DNS AAAA record: %w", err)
		}
		return
	}

	_, err = c.DNS.Records.Edit(ctx, recordID,
		dns.RecordEditParams{
			ZoneID: cloudflare.F(*c.zoneID),
			Body:   dns.AAAARecordParam{Content: cloudflare.F(ip.To16().String())}})
	if err != nil {
		err = fmt.Errorf("failed to edit DNS AAAA record: %s", err)
	}
	return
}

// findZoneID queries the Cloudflare API to find the zone ID for the specified zone name
// The zone ID is required for subsequent DNS record operations
func (c *client) findZoneID(ctx context.Context, zone string) (zoneID *string, err error) {
	// Query Cloudflare API for zones matching the specified name
	res, err := c.Zones.List(ctx, zones.ZoneListParams{Name: cloudflare.F(zone)})
	if err != nil {
		return nil, fmt.Errorf("failed to find public ip: %w", err)
	}

	// Extract the zone ID from the first matching zone
	if len(res.Result) != 0 {
		zoneID = &res.Result[0].ID
		return
	}
	err = fmt.Errorf("failed to find id for zone %s", zone)
	return
}
