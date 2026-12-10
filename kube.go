package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const saDir = "/var/run/secrets/kubernetes.io/serviceaccount"

// kubeClient spricht die Kubernetes-API direkt per HTTP an, ohne client-go.
type kubeClient struct {
	base      string
	tokenFile string
	token     string
	http      *http.Client
}

func newKubeClient() (*kubeClient, error) {
	c := &kubeClient{
		base:      os.Getenv("KUBE_API"),
		token:     os.Getenv("KUBE_TOKEN"),
		tokenFile: saDir + "/token",
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}

	if c.base == "" {
		host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
		if host == "" {
			return nil, fmt.Errorf("weder KUBE_API noch KUBERNETES_SERVICE_HOST gesetzt")
		}
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		c.base = "https://" + host + ":" + port
		ca, err := os.ReadFile(saDir + "/ca.crt")
		if err != nil {
			return nil, fmt.Errorf("CA lesen: %w", err)
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(ca)
		tlsCfg.RootCAs = pool
	}
	if os.Getenv("KUBE_INSECURE") == "true" {
		tlsCfg.InsecureSkipVerify = true
	}
	c.http = &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsCfg},
	}
	return c, nil
}

func (c *kubeClient) bearer() string {
	if c.token != "" {
		return c.token
	}
	// Projizierte Tokens werden rotiert, deshalb bei jeder Anfrage neu lesen.
	b, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (c *kubeClient) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	if t := c.bearer(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("GET %s: %s: %s", path, resp.Status, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Ausschnitte der API-Objekte, die das Dashboard braucht.

type nodeList struct {
	Items []node `json:"items"`
}

type node struct {
	Metadata struct {
		Name   string            `json:"name"`
		Labels map[string]string `json:"labels"`
	} `json:"metadata"`
	Status struct {
		Capacity    map[string]string `json:"capacity"`
		Allocatable map[string]string `json:"allocatable"`
		Addresses   []struct {
			Type    string `json:"type"`
			Address string `json:"address"`
		} `json:"addresses"`
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
		} `json:"conditions"`
		NodeInfo struct {
			KernelVersion           string `json:"kernelVersion"`
			OSImage                 string `json:"osImage"`
			KubeletVersion          string `json:"kubeletVersion"`
			ContainerRuntimeVersion string `json:"containerRuntimeVersion"`
		} `json:"nodeInfo"`
	} `json:"status"`
}

type fsStats struct {
	CapacityBytes  uint64 `json:"capacityBytes"`
	UsedBytes      uint64 `json:"usedBytes"`
	AvailableBytes uint64 `json:"availableBytes"`
}

type ifaceRaw struct {
	Name    string `json:"name"`
	RxBytes uint64 `json:"rxBytes"`
	TxBytes uint64 `json:"txBytes"`
}

type summary struct {
	Node struct {
		StartTime time.Time `json:"startTime"`
		CPU       struct {
			UsageNanoCores uint64 `json:"usageNanoCores"`
		} `json:"cpu"`
		Memory struct {
			WorkingSetBytes uint64 `json:"workingSetBytes"`
			AvailableBytes  uint64 `json:"availableBytes"`
		} `json:"memory"`
		Network struct {
			Name       string     `json:"name"`
			RxBytes    uint64     `json:"rxBytes"`
			TxBytes    uint64     `json:"txBytes"`
			Interfaces []ifaceRaw `json:"interfaces"`
		} `json:"network"`
		Fs      fsStats `json:"fs"`
		Runtime struct {
			ImageFs fsStats `json:"imageFs"`
		} `json:"runtime"`
	} `json:"node"`
	Pods []struct {
		PodRef struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"podRef"`
		CPU struct {
			UsageNanoCores uint64 `json:"usageNanoCores"`
		} `json:"cpu"`
		Memory struct {
			WorkingSetBytes uint64 `json:"workingSetBytes"`
		} `json:"memory"`
	} `json:"pods"`
}
