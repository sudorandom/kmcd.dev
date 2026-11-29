package gateway

import (
	"fmt"

	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"
)

// MakeOrderRequest constructs a realistic CreateOrderRequest of configurable size.
func MakeOrderRequest(itemCount, tagCount, feeCount int) *gatewayv1.CreateOrderRequest {
	tags := make([]string, tagCount)
	for i := range tagCount {
		tags[i] = fmt.Sprintf("segment-%02d", i)
	}

	fees := make(map[string]uint64, feeCount)
	for i := range feeCount {
		fees[fmt.Sprintf("fee_code_%02d", i)] = uint64(150 + i*25)
	}

	items := make([]*gatewayv1.OrderItem, itemCount)
	for i := range itemCount {
		items[i] = &gatewayv1.OrderItem{
			Sku:            fmt.Sprintf("SKU-%05d", 10000+i),
			Name:           fmt.Sprintf("Industrial Sensor Module Gen-%d", (i%5)+1),
			Quantity:       uint32((i % 4) + 1),
			UnitPriceCents: int64(1999 + (i%10)*500),
			Modifiers:      []string{"calibrated", "rohs-compliant"},
		}
	}

	return &gatewayv1.CreateOrderRequest{
		OrderId:           "ord_01j9f8k3m2p4q7r8",
		CustomerEmail:     "procurement@acme.example",
		Currency:          "USD",
		Notes:             "Deliver to Loading Dock B between 08:00 and 16:00 local time.",
		Tags:              tags,
		FeeBreakdownCents: fees,
		Items:             items,
	}
}

// MakeEventsRequest constructs a realistic batch telemetry payload.
func MakeEventsRequest(eventCount, metricCount int) *gatewayv1.IngestEventsRequest {
	metrics := make(map[string]uint64, metricCount)
	for i := range metricCount {
		metrics[fmt.Sprintf("metric_%02d", i)] = uint64(1000 + i*73)
	}

	events := make([]*gatewayv1.TelemetryEvent, eventCount)
	for i := range eventCount {
		events[i] = &gatewayv1.TelemetryEvent{
			EventId:         fmt.Sprintf("evt_%06d", i),
			Name:            "edge.http.request.completed",
			TimestampUnixMs: 1_760_000_000_000 + int64(i*15),
			Value:           float64(12.5) + float64(i%20)*0.75,
			Labels:          []string{"region=eu-central-1", "tier=edge", "status=200"},
		}
	}

	return &gatewayv1.IngestEventsRequest{
		BatchId:      "batch_01j9f8k3z9",
		Source:       "edge-proxy-fra-04",
		MetricTotals: metrics,
		Events:       events,
	}
}

func SmallOrder() *gatewayv1.CreateOrderRequest  { return MakeOrderRequest(2, 3, 3) }
func MediumOrder() *gatewayv1.CreateOrderRequest { return MakeOrderRequest(40, 12, 10) }
func LargeOrder() *gatewayv1.CreateOrderRequest  { return MakeOrderRequest(400, 40, 30) }
func LargeEvents() *gatewayv1.IngestEventsRequest {
	return MakeEventsRequest(400, 40)
}
