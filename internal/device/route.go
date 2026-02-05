package device

import (
	"time"
)

type Route struct {
	Prefix     string `json:"prefix" xml:"prefix"`
	NextHop    string `json:"next_hop" xml:"next-hop"`
	Interface  string `json:"interface" xml:"interface"`
	Metric     int    `json:"metric" xml:"metric"`
	Protocol   string `json:"protocol" xml:"protocol"`
	Preference int    `json:"preference" xml:"preference"`
	Active     bool   `json:"active" xml:"active"`
}

func (d *Device) GetAllRoutes() []*Route {
	d.mu.RLock()
	defer d.mu.RUnlock()
	routes := make([]*Route, len(d.RoutingTable))
	copy(routes, d.RoutingTable)
	return routes
}

func (d *Device) AddRoute(route *Route) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.RoutingTable = append(d.RoutingTable, route)
	d.LastUpdated = time.Now()
}

func (d *Device) RemoveRoute(prefix string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, r := range d.RoutingTable {
		if r.Prefix == prefix {
			d.RoutingTable = append(d.RoutingTable[:i], d.RoutingTable[i+1:]...)
			break
		}
	}
	d.LastUpdated = time.Now()
}