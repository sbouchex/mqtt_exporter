package main

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func TestSampleCleanupInterval(t *testing.T) {
	tests := []struct {
		name       string
		purgeDelay int64
		want       time.Duration
	}{
		{name: "short purge delay", purgeDelay: 1, want: time.Second},
		{name: "long purge delay is capped", purgeDelay: 3600, want: time.Minute},
		{name: "nonpositive purge delay", purgeDelay: 0, want: time.Second},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := sampleCleanupInterval(test.purgeDelay); got != test.want {
				t.Errorf("sampleCleanupInterval(%d) = %s, want %s", test.purgeDelay, got, test.want)
			}
		})
	}
}

func TestPurgeExpiredPushMetrics(t *testing.T) {
	metrics := newPushMetrics("mqtt_exporter_")
	registry := prometheus.NewRegistry()
	for _, metric := range []*prometheus.CounterVec{
		metrics.topic,
		metrics.sensor,
		metrics.topicBytes,
		metrics.sensorBytes,
	} {
		if err := registry.Register(metric); err != nil {
			t.Fatal(err)
		}
	}

	metrics.recordTopic("dev/wifi/rssi", 12)
	metrics.recordSensor("sensors_arduino_wifi", 12)
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	if len(families) != 4 {
		t.Fatalf("got %d counter families before purge, want 4", len(families))
	}

	metrics.purgeExpired(time.Now().Add(2*time.Second), time.Second)

	families, err = registry.Gather()
	if err != nil {
		t.Fatal(err)
	}

	expiredMetrics := map[string]struct {
		labelName  string
		labelValue string
	}{
		"mqtt_exporter_pushes_per_topic_total":  {"topic", "dev/wifi/rssi"},
		"mqtt_exporter_bytes_per_topic_total":   {"topic", "dev/wifi/rssi"},
		"mqtt_exporter_pushes_per_sensor_total": {"sensor", "sensors_arduino_wifi"},
		"mqtt_exporter_bytes_per_sensor_total":  {"sensor", "sensors_arduino_wifi"},
	}
	for _, family := range families {
		expired, ok := expiredMetrics[family.GetName()]
		if !ok {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == expired.labelName && label.GetValue() == expired.labelValue {
					t.Errorf("expired metric %s{%s=%q} was not removed", family.GetName(), expired.labelName, expired.labelValue)
				}
			}
		}
	}
}

func TestPushMetricsCountByTopicAndSensor(t *testing.T) {
	metrics := newPushMetrics("mqtt_exporter_")
	registry := prometheus.NewRegistry()
	for _, metric := range []*prometheus.CounterVec{
		metrics.topic,
		metrics.sensor,
		metrics.topicBytes,
		metrics.sensorBytes,
	} {
		if err := registry.Register(metric); err != nil {
			t.Fatal(err)
		}
	}

	metrics.topic.WithLabelValues("zigbee2mqtt/living_room").Inc()
	metrics.topic.WithLabelValues("zigbee2mqtt/living_room").Inc()
	metrics.sensor.WithLabelValues("sensors_prises").Inc()
	metrics.topicBytes.WithLabelValues("zigbee2mqtt/living_room").Add(128)
	metrics.topicBytes.WithLabelValues("zigbee2mqtt/living_room").Add(64)
	metrics.sensorBytes.WithLabelValues("sensors_prises").Add(128)

	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}

	checkCounter := func(name, labelName, labelValue string, want float64) {
		t.Helper()
		for _, family := range families {
			if family.GetName() != name {
				continue
			}
			for _, metric := range family.GetMetric() {
				for _, label := range metric.GetLabel() {
					if label.GetName() == labelName && label.GetValue() == labelValue {
						if got := metric.GetCounter().GetValue(); got != want {
							t.Errorf("%s{%s=%q} = %v, want %v", name, labelName, labelValue, got, want)
						}
						return
					}
				}
			}
		}
		t.Errorf("metric %s{%s=%q} not found", name, labelName, labelValue)
	}

	checkCounter("mqtt_exporter_pushes_per_topic_total", "topic", "zigbee2mqtt/living_room", 2)
	checkCounter("mqtt_exporter_pushes_per_sensor_total", "sensor", "sensors_prises", 1)
	checkCounter("mqtt_exporter_bytes_per_topic_total", "topic", "zigbee2mqtt/living_room", 192)
	checkCounter("mqtt_exporter_bytes_per_sensor_total", "sensor", "sensors_prises", 128)
}
