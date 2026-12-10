package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testNodes = `{"items":[
 {"metadata":{"name":"worker-1","labels":{}},
  "status":{"capacity":{"cpu":"4","memory":"16000000Ki"},
   "addresses":[{"type":"InternalIP","address":"10.0.0.12"}],
   "conditions":[{"type":"Ready","status":"True"}],
   "nodeInfo":{"kernelVersion":"6.18.65-talos","osImage":"Talos (v1.14.7)","kubeletVersion":"v1.37.1","containerRuntimeVersion":"containerd://2.3.7"}}},
 {"metadata":{"name":"controlplane-1","labels":{"node-role.kubernetes.io/control-plane":""}},
  "status":{"capacity":{"cpu":"8","memory":"32Gi"},
   "addresses":[{"type":"InternalIP","address":"10.0.0.11"}],
   "conditions":[{"type":"Ready","status":"True"}],
   "nodeInfo":{"kernelVersion":"6.18.65-talos","osImage":"Talos (v1.14.7)","kubeletVersion":"v1.37.1"}}}]}`

func testSummary(rx uint64) string {
	return `{"node":{"startTime":"2026-12-08T10:00:00Z",
  "cpu":{"usageNanoCores":2000000000},
  "memory":{"workingSetBytes":8589934592},
  "network":{"interfaces":[
    {"name":"enp86s0","rxBytes":` + itoa(rx) + `,"txBytes":1000},
    {"name":"flannel.1","rxBytes":999999999,"txBytes":999999999},
    {"name":"veth1234","rxBytes":999999999,"txBytes":999999999},
    {"name":"bond0","rxBytes":0,"txBytes":0},
    {"name":"sit0","rxBytes":0,"txBytes":0}]},
  "fs":{"capacityBytes":100000000000,"usedBytes":25000000000},
  "runtime":{"imageFs":{"capacityBytes":100000000000,"usedBytes":5000000000}}},
 "pods":[
  {"podRef":{"name":"a","namespace":"x"},"cpu":{"usageNanoCores":100000000},"memory":{"workingSetBytes":1000}},
  {"podRef":{"name":"b","namespace":"y"},"cpu":{"usageNanoCores":500000000},"memory":{"workingSetBytes":2000}}]}`
}

func itoa(n uint64) string {
	b := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestCollect(t *testing.T) {
	rx := uint64(10000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			http.Error(w, "unauthorized", 401)
			return
		}
		switch r.URL.Path {
		case "/api/v1/nodes":
			w.Write([]byte(testNodes))
		default:
			w.Write([]byte(testSummary(rx)))
		}
	}))
	defer srv.Close()

	k := &kubeClient{base: srv.URL, token: "test", http: srv.Client()}
	c := newCollector(k)
	c.collect(context.Background())
	// zweite Messung für die Netzwerkrate
	rx += 30000
	time.Sleep(20 * time.Millisecond)
	c.collect(context.Background())

	s := c.get()
	if len(s.Nodes) != 2 {
		t.Fatalf("erwartet 2 Nodes, bekommen %d", len(s.Nodes))
	}
	cp := s.Nodes[0]
	if cp.Name != "controlplane-1" || cp.Role != "control-plane" {
		t.Fatalf("Control Plane zuerst erwartet, bekommen %s/%s", cp.Name, cp.Role)
	}
	if cp.CPUPercent != 25 {
		t.Errorf("CPU %% = %v, erwartet 25", cp.CPUPercent)
	}
	if cp.MemPercent != 25 {
		t.Errorf("RAM %% = %v, erwartet 25", cp.MemPercent)
	}
	if cp.DiskPercent != 25 {
		t.Errorf("Disk %% = %v, erwartet 25", cp.DiskPercent)
	}
	if cp.RxRate <= 0 {
		t.Errorf("RxRate = %v, erwartet > 0", cp.RxRate)
	}
	if len(cp.Interfaces) != 1 || cp.Interfaces[0] != "enp86s0" {
		t.Errorf("Interfaces = %v, erwartet [enp86s0]", cp.Interfaces)
	}
	if len(cp.History) != 2 {
		t.Errorf("History = %d, erwartet 2", len(cp.History))
	}
	if cp.TopPods[0].Name != "b" {
		t.Errorf("Top-Pod %s, erwartet b", cp.TopPods[0].Name)
	}
	if !cp.Ready || cp.IP != "10.0.0.11" {
		t.Errorf("Ready/IP falsch: %v %s", cp.Ready, cp.IP)
	}
}

func TestQuantities(t *testing.T) {
	cases := map[string]float64{"4": 4, "3800m": 3.8, "500m": 0.5}
	for in, want := range cases {
		if got := parseCPU(in); got != want {
			t.Errorf("parseCPU(%q) = %v, erwartet %v", in, got, want)
		}
	}
	bc := map[string]uint64{"16Ki": 16384, "2Gi": 2 << 30, "500M": 500e6, "1024": 1024}
	for in, want := range bc {
		if got := parseBytes(in); got != want {
			t.Errorf("parseBytes(%q) = %v, erwartet %v", in, got, want)
		}
	}
}
