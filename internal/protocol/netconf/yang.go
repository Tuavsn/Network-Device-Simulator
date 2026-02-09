package netconf

import (
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sirupsen/logrus"
)

type YangManager struct {
	mu sync.RWMutex

	models    map[string]*YangModel
	logger    *logrus.Logger
	modelPath string
}

type YangModel struct {
	Name        string
	Namespace   string
	Prefix      string
	Revision    string
	Description string
	Content     string
	Imports     []string
	Features    []string
	Containers  []string
}

func NewYangManager() *YangManager {
	return &YangManager{
		models:    make(map[string]*YangModel),
		logger:    logrus.New(),
		modelPath: "./yang",
	}
}

func (ym *YangManager) GetAllModels() []*YangModel {
	ym.mu.RLock()
	defer ym.mu.RUnlock()

	models := make([]*YangModel, 0, len(ym.models))
	for _, model := range ym.models {
		models = append(models, model)
	}
	return models
}

func (ym *YangManager) GetModel(name string) *YangModel {
	ym.mu.RLock()
	defer ym.mu.RUnlock()
	return ym.models[name]
}

func (ym *YangManager) SetModelPath(path string) {
	ym.modelPath = path
}

func (ym *YangManager) GetCapabilities() []string {
	ym.mu.RLock()
	defer ym.mu.RUnlock()

	caps := make([]string, 0, len(ym.models))
	for _, model := range ym.models {
		cap := fmt.Sprintf("%s?module=%s", model.Namespace, model.Name)
		if model.Revision != "" {
			cap += "&revision=" + model.Revision
		}
		caps = append(caps, cap)
	}
	return caps
}

func (ym *YangManager) LoadModelFromFile(filepath string) error {
	content, err := ioutil.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("failed to read YANG file: %v", err)
	}

	// Extract model name from filename
	name := strings.TrimSuffix(filepath, ".yang")
	name = strings.TrimPrefix(name, ym.modelPath+"/")

	return ym.LoadModel(name, string(content))
}

func (ym *YangManager) LoadModelsFromDirectory(dirPath string) error {
	ym.modelPath = dirPath

	if _, err := os.Stat(dirPath); os.IsNotExist(err) {
		ym.logger.Warnf("YANG model directory does not exist: %s", dirPath)
		return nil
	}

	return filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, ".yang") {
			if err := ym.LoadModelFromFile(path); err != nil {
				ym.logger.Warnf("Failed to load YANG model %s: %v", path, err)
			}
		}
		return nil
	})
}

func (ym *YangManager) LoadModel(name, content string) error {
	ym.mu.Lock()
	defer ym.mu.Unlock()

	model := &YangModel{
		Name:    name,
		Content: content,
	}

	// Parse basic YANG information
	ym.parseYangBasics(model, content)

	ym.models[name] = model
	ym.logger.Infof("Loaded YANG model: %s (revision: %s)", name, model.Revision)

	return nil
}

func (ym *YangManager) parseYangBasics(model *YangModel, content string) {
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "namespace ") {
			model.Namespace = extractQuoted(line)
		} else if strings.HasPrefix(line, "prefix ") {
			model.Prefix = extractQuoted(line)
		} else if strings.HasPrefix(line, "revision ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				model.Revision = strings.Trim(parts[1], `"{}`)
			}
		} else if strings.HasPrefix(line, "description ") {
			model.Description = extractQuoted(line)
		} else if strings.HasPrefix(line, "import ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				model.Imports = append(model.Imports, parts[1])
			}
		} else if strings.HasPrefix(line, "feature ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				model.Features = append(model.Features, parts[1])
			}
		} else if strings.HasPrefix(line, "container ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				model.Containers = append(model.Containers, parts[1])
			}
		}
	}
}

func extractQuoted(line string) string {
	start := strings.Index(line, `"`)
	if start == -1 {
		return ""
	}
	end := strings.LastIndex(line, `"`)
	if end == -1 || end <= start {
		return ""
	}
	return line[start+1 : end]
}

// Default YANG Models
func (ym *YangManager) LoadDefaultModels() {
	// ietf-interfaces
	ym.LoadModel("ietf-interfaces", `module ietf-interfaces {
  namespace "urn:ietf:params:xml:ns:yang:ietf-interfaces";
  prefix if;
  
  revision "2018-02-20" {
    description "Updated to support NMDA";
  }
  
  container interfaces {
    list interface {
      key "name";
      leaf name { type string; }
      leaf description { type string; }
      leaf type { type identityref { base interface-type; } }
      leaf enabled { type boolean; default true; }
    }
  }
  
  container interfaces-state {
    config false;
    list interface {
      key "name";
      leaf name { type string; }
      leaf type { type identityref { base interface-type; } }
      leaf admin-status { type enumeration { enum up; enum down; enum testing; } }
      leaf oper-status { type enumeration { enum up; enum down; enum testing; enum unknown; } }
      leaf if-index { type int32; }
      leaf phys-address { type string; }
      leaf speed { type uint64; }
      container statistics {
        leaf discontinuity-time { type yang:date-and-time; }
        leaf in-octets { type yang:counter64; }
        leaf in-unicast-pkts { type yang:counter64; }
        leaf in-broadcast-pkts { type yang:counter64; }
        leaf in-multicast-pkts { type yang:counter64; }
        leaf in-discards { type yang:counter32; }
        leaf in-errors { type yang:counter32; }
        leaf out-octets { type yang:counter64; }
        leaf out-unicast-pkts { type yang:counter64; }
        leaf out-broadcast-pkts { type yang:counter64; }
        leaf out-multicast-pkts { type yang:counter64; }
        leaf out-discards { type yang:counter32; }
        leaf out-errors { type yang:counter32; }
      }
    }
  }
}`)

	// ietf-ip
	ym.LoadModel("ietf-ip", `module ietf-ip {
  namespace "urn:ietf:params:xml:ns:yang:ietf-ip";
  prefix ip;
  
  import ietf-interfaces { prefix if; }
  
  revision "2018-02-22" {
    description "Updated to support NMDA";
  }
  
  augment "/if:interfaces/if:interface" {
    container ipv4 {
      presence "Enables IPv4";
      leaf enabled { type boolean; default true; }
      leaf forwarding { type boolean; default false; }
      leaf mtu { type uint16; }
      list address {
        key "ip";
        leaf ip { type inet:ipv4-address-no-zone; }
        choice subnet {
          leaf prefix-length { type uint8 { range "0..32"; } }
          leaf netmask { type yang:dotted-quad; }
        }
      }
    }
    container ipv6 {
      presence "Enables IPv6";
      leaf enabled { type boolean; default true; }
      leaf forwarding { type boolean; default false; }
      leaf mtu { type uint32; }
      list address {
        key "ip";
        leaf ip { type inet:ipv6-address-no-zone; }
        leaf prefix-length { type uint8 { range "0..128"; } }
      }
    }
  }
}`)

	// ietf-system
	ym.LoadModel("ietf-system", `module ietf-system {
  namespace "urn:ietf:params:xml:ns:yang:ietf-system";
  prefix sys;
  
  revision "2014-08-06" {
    description "Initial revision";
  }
  
  container system {
    leaf contact { type string; }
    leaf hostname { type inet:domain-name; }
    leaf location { type string; }
    container clock {
      choice timezone {
        leaf timezone-name { type timezone-name; }
        leaf timezone-utc-offset { type int16 { range "-1500..1500"; } }
      }
    }
    container ntp {
      leaf enabled { type boolean; default true; }
      list server {
        key "name";
        leaf name { type string; }
        choice transport {
          case udp {
            container udp {
              leaf address { type inet:host; }
              leaf port { type inet:port-number; default 123; }
            }
          }
        }
      }
    }
    container dns-resolver {
      list server {
        key "name";
        ordered-by user;
        leaf name { type string; }
        choice transport {
          case udp-and-tcp {
            container udp-and-tcp {
              leaf address { type inet:ip-address; }
              leaf port { type inet:port-number; default 53; }
            }
          }
        }
      }
      leaf-list search { type inet:domain-name; }
    }
  }
  
  container system-state {
    config false;
    container platform {
      leaf os-name { type string; }
      leaf os-release { type string; }
      leaf os-version { type string; }
      leaf machine { type string; }
    }
    container clock {
      leaf current-datetime { type yang:date-and-time; }
      leaf boot-datetime { type yang:date-and-time; }
    }
  }
  
  rpc set-current-datetime {
    input {
      leaf current-datetime { type yang:date-and-time; mandatory true; }
    }
  }
  
  rpc system-restart {
  }
  
  rpc system-shutdown {
  }
}`)

	// ietf-routing
	ym.LoadModel("ietf-routing", `module ietf-routing {
  namespace "urn:ietf:params:xml:ns:yang:ietf-routing";
  prefix rt;
  
  revision "2018-03-13" {
    description "Network Management Datastore Architecture revision";
  }
  
  container routing {
    container routing-instance {
      leaf name { type string; }
      leaf type { type identityref { base routing-instance; } }
      leaf enabled { type boolean; default true; }
      leaf router-id { type yang:dotted-quad; }
      container routing-protocols {
        list routing-protocol {
          key "type name";
          leaf type { type identityref { base routing-protocol; } }
          leaf name { type string; }
          container static-routes {
          }
        }
      }
      container ribs {
        list rib {
          key "name";
          leaf name { type string; }
          leaf address-family { type identityref { base address-family; } }
          container routes {
            list route {
              leaf route-preference { type uint32; }
              container next-hop {
                choice next-hop-options {
                  leaf next-hop-address { type inet:ip-address; }
                  leaf outgoing-interface { type if:interface-ref; }
                }
              }
            }
          }
        }
      }
    }
  }
}`)

	ym.logger.Infof("Loaded %d default YANG models", len(ym.models))
}
