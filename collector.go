package main

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

const historyLen = 240 // bei 15 s Intervall eine Stunde

type sample struct {
	T      int64   `json:"t"`
	CPU    float64 `json:"cpu"`
	Mem    float64 `json:"mem"`
	RxRate float64 `json:"rx"`
	TxRate float64 `json:"tx"`
}

type podStat struct {
	Name      string  `json:"name"`
	Namespace string  `json:"namespace"`
	CPUCores  float64 `json:"cpuCores"`
	MemBytes  uint64  `json:"memBytes"`
}

type nodeStat struct {
	Name           string    `json:"name"`
	Role           string    `json:"role"`
	IP             string    `json:"ip"`
	Ready          bool      `json:"ready"`
	OSImage        string    `json:"osImage"`
	Kernel         string    `json:"kernel"`
	Kubelet        string    `json:"kubelet"`
	Runtime        string    `json:"runtime"`
	StartTime      time.Time `json:"startTime"`
	CPUCores       float64   `json:"cpuCores"`
	CPUUsedCores   float64   `json:"cpuUsedCores"`
	CPUPercent     float64   `json:"cpuPercent"`
	MemTotal       uint64    `json:"memTotal"`
	MemUsed        uint64    `json:"memUsed"`
	MemPercent     float64   `json:"memPercent"`
	DiskTotal      uint64    `json:"diskTotal"`
	DiskUsed       uint64    `json:"diskUsed"`
	DiskPercent    float64   `json:"diskPercent"`
	ImageFsTotal   uint64    `json:"imageFsTotal"`
	ImageFsUsed    uint64    `json:"imageFsUsed"`
	RxRate         float64   `json:"rxRate"`
	TxRate         float64   `json:"txRate"`
	Interfaces     []string  `json:"interfaces"`
	PodCount       int       `json:"podCount"`
	TopPods        []podStat `json:"topPods"`
	History        []sample  `json:"history"`
	Error          string    `json:"error,omitempty"`
	rx, tx         uint64
	lastSampleTime time.Time
}

type snapshot struct {
	UpdatedAt time.Time   `json:"updatedAt"`
	Nodes     []*nodeStat `json:"nodes"`
	Error     string      `json:"error,omitempty"`
}

type collector struct {
	kube *kubeClient
	mu   sync.RWMutex
	snap snapshot
	prev map[string]*nodeStat
}

func newCollector(k *kubeClient) *collector {
	return &collector{kube: k, prev: map[string]*nodeStat{}}
}

func (c *collector) run(ctx context.Context, every time.Duration) {
	c.collect(ctx)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.collect(ctx)
		}
	}
}

func (c *collector) get() snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

func (c *collector) collect(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	now := time.Now()

	var nl nodeList
	if err := c.kube.getJSON(ctx, "/api/v1/nodes", &nl); err != nil {
		log.Printf("Nodes abrufen: %v", err)
		c.mu.Lock()
		c.snap.Error = err.Error()
		c.mu.Unlock()
		return
	}

	nodes := make([]*nodeStat, 0, len(nl.Items))
	for _, n := range nl.Items {
		ns := &nodeStat{
			Name:     n.Metadata.Name,
			Role:     "worker",
			OSImage:  n.Status.NodeInfo.OSImage,
			Kernel:   n.Status.NodeInfo.KernelVersion,
			Kubelet:  n.Status.NodeInfo.KubeletVersion,
			Runtime:  n.Status.NodeInfo.ContainerRuntimeVersion,
			CPUCores: parseCPU(n.Status.Capacity["cpu"]),
			MemTotal: parseBytes(n.Status.Capacity["memory"]),
		}
		if _, ok := n.Metadata.Labels["node-role.kubernetes.io/control-plane"]; ok {
			ns.Role = "control-plane"
		}
		for _, a := range n.Status.Addresses {
			if a.Type == "InternalIP" {
				ns.IP = a.Address
				break
			}
		}
		for _, cond := range n.Status.Conditions {
			if cond.Type == "Ready" {
				ns.Ready = cond.Status == "True"
			}
		}

		var s summary
		if err := c.kube.getJSON(ctx, "/api/v1/nodes/"+n.Metadata.Name+"/proxy/stats/summary", &s); err != nil {
			log.Printf("Stats %s: %v", n.Metadata.Name, err)
			ns.Error = err.Error()
		} else {
			fillFromSummary(ns, &s)
		}

		c.mu.RLock()
		prev := c.prev[ns.Name]
		c.mu.RUnlock()
		if prev != nil {
			ns.History = prev.History
			if ns.Error == "" && !prev.lastSampleTime.IsZero() {
				dt := now.Sub(prev.lastSampleTime).Seconds()
				if dt > 0 && ns.rx >= prev.rx && ns.tx >= prev.tx {
					ns.RxRate = float64(ns.rx-prev.rx) / dt
					ns.TxRate = float64(ns.tx-prev.tx) / dt
				}
			}
		}
		if ns.Error == "" {
			ns.lastSampleTime = now
			ns.History = append(ns.History, sample{
				T: now.Unix(), CPU: ns.CPUPercent, Mem: ns.MemPercent,
				RxRate: ns.RxRate, TxRate: ns.TxRate,
			})
			if len(ns.History) > historyLen {
				ns.History = ns.History[len(ns.History)-historyLen:]
			}
		} else if prev != nil {
			ns.lastSampleTime = prev.lastSampleTime
			ns.rx, ns.tx = prev.rx, prev.tx
		}
		nodes = append(nodes, ns)
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Role != nodes[j].Role {
			return nodes[i].Role == "control-plane"
		}
		return nodes[i].Name < nodes[j].Name
	})

	c.mu.Lock()
	c.prev = map[string]*nodeStat{}
	for _, n := range nodes {
		c.prev[n.Name] = n
	}
	c.snap = snapshot{UpdatedAt: now, Nodes: nodes}
	c.mu.Unlock()
}

func fillFromSummary(ns *nodeStat, s *summary) {
	ns.StartTime = s.Node.StartTime
	ns.CPUUsedCores = float64(s.Node.CPU.UsageNanoCores) / 1e9
	if ns.CPUCores > 0 {
		ns.CPUPercent = ns.CPUUsedCores / ns.CPUCores * 100
	}
	ns.MemUsed = s.Node.Memory.WorkingSetBytes
	if ns.MemTotal > 0 {
		ns.MemPercent = float64(ns.MemUsed) / float64(ns.MemTotal) * 100
	}
	ns.DiskTotal = s.Node.Fs.CapacityBytes
	ns.DiskUsed = s.Node.Fs.UsedBytes
	if ns.DiskTotal > 0 {
		ns.DiskPercent = float64(ns.DiskUsed) / float64(ns.DiskTotal) * 100
	}
	ns.ImageFsTotal = s.Node.Runtime.ImageFs.CapacityBytes
	ns.ImageFsUsed = s.Node.Runtime.ImageFs.UsedBytes
	ns.rx, ns.tx, ns.Interfaces = networkTotals(s)

	ns.PodCount = len(s.Pods)
	pods := make([]podStat, 0, len(s.Pods))
	for _, p := range s.Pods {
		pods = append(pods, podStat{
			Name:      p.PodRef.Name,
			Namespace: p.PodRef.Namespace,
			CPUCores:  float64(p.CPU.UsageNanoCores) / 1e9,
			MemBytes:  p.Memory.WorkingSetBytes,
		})
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].CPUCores > pods[j].CPUCores })
	if len(pods) > 8 {
		pods = pods[:8]
	}
	ns.TopPods = pods
}

// Präfixe virtueller Schnittstellen, die nicht in den Node-Durchsatz zählen.
var virtualIfacePrefixes = []string{
	"lo", "veth", "cni", "flannel", "kube-", "cali", "cilium", "lxc",
	"docker", "br-", "virbr", "tunl", "vxlan", "dummy", "nodelocaldns",
	// Tunnel- und Hilfsschnittstellen, die der Kernel von sich aus anlegt
	"sit", "ip6tnl", "ip_vti", "ip6_vti", "ip6gre", "gre", "erspan", "teql",
}

func isVirtualIface(name string) bool {
	for _, p := range virtualIfacePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// networkTotals summiert Rx/Tx der physischen Schnittstellen. Kubelet meldet
// oben nur die Schnittstelle "eth0"; heißt die Karte anders (z. B. enp86s0),
// stehen dort Nullen.
func networkTotals(s *summary) (rx, tx uint64, names []string) {
	for _, i := range s.Node.Network.Interfaces {
		// Leere Schnittstellen (z. B. bond0 ohne Ports) nicht anzeigen.
		if isVirtualIface(i.Name) || i.RxBytes+i.TxBytes == 0 {
			continue
		}
		rx += i.RxBytes
		tx += i.TxBytes
		names = append(names, i.Name)
	}
	if len(names) == 0 && s.Node.Network.Name != "" {
		return s.Node.Network.RxBytes, s.Node.Network.TxBytes, []string{s.Node.Network.Name}
	}
	sort.Strings(names)
	return rx, tx, names
}
