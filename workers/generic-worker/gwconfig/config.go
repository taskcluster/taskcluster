package gwconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"reflect"
	"sync"

	tcclient "github.com/taskcluster/taskcluster/v119/clients/client-go"
)

type (
	PreloadedDirectoryCache struct {
		CacheName string `json:"cacheName"`
		Location  string `json:"location"`
	}

	// Generic Worker config
	Config struct {
		PrivateConfig
		PublicConfig

		// a lock for access to ClientID, AccessToken, and
		// Certificate, since these values must change as a group
		credsMutex sync.Mutex
	}

	PublicConfig struct {
		PublicEngineConfig
		PublicPlatformConfig
		AllowedHighMemoryDurationSecs  uint64                    `json:"allowedHighMemoryDurationSecs"`
		AvailabilityZone               string                    `json:"availabilityZone"`
		CachesDir                      string                    `json:"cachesDir"`
		Capacity                       uint8                     `json:"capacity"`
		CleanUpTaskDirs                bool                      `json:"cleanUpTaskDirs"`
		ClientID                       string                    `json:"clientId"`
		CreateObjectArtifacts          bool                      `json:"createObjectArtifacts"`
		DisableOOMProtection           bool                      `json:"disableOOMProtection"`
		DisableReboots                 bool                      `json:"disableReboots"`
		DownloadsDir                   string                    `json:"downloadsDir"`
		Ed25519SigningKeyLocation      string                    `json:"ed25519SigningKeyLocation"`
		EnableChainOfTrust             bool                      `json:"enableChainOfTrust"`
		EnableInteractive              bool                      `json:"enableInteractive"`
		EnableLiveLog                  bool                      `json:"enableLiveLog"`
		EnableMetadata                 bool                      `json:"enableMetadata"`
		EnableMounts                   bool                      `json:"enableMounts"`
		EnableOSGroups                 bool                      `json:"enableOSGroups"`
		EnableResourceMonitor          bool                      `json:"enableResourceMonitor"`
		EnableTaskclusterProxy         bool                      `json:"enableTaskclusterProxy"`
		IdleTimeoutSecs                uint                      `json:"idleTimeoutSecs"`
		InstanceID                     string                    `json:"instanceId"`
		InstanceType                   string                    `json:"instanceType"`
		InteractivePort                uint16                    `json:"interactivePort"`
		LiveLogExecutable              string                    `json:"livelogExecutable"`
		LiveLogPortBase                uint16                    `json:"livelogPortBase"`
		LiveLogExposePort              uint16                    `json:"livelogExposePort"`
		MaxMemoryUsagePercent          uint64                    `json:"maxMemoryUsagePercent"`
		MaxTaskRunTime                 uint32                    `json:"maxTaskRunTime"`
		MinAvailableMemoryBytes        uint64                    `json:"minAvailableMemoryBytes"`
		NumberOfTasksToRun             uint                      `json:"numberOfTasksToRun"`
		PreloadedDirectoryCaches       []PreloadedDirectoryCache `json:"preloadedDirectoryCaches,omitempty"`
		PrivateIP                      net.IP                    `json:"privateIP"`
		ProvisionerID                  string                    `json:"provisionerId"`
		PublicIP                       net.IP                    `json:"publicIP"`
		Region                         string                    `json:"region"`
		RequiredDiskSpaceMegabytes     uint                      `json:"requiredDiskSpaceMegabytes"`
		ReservedArtifactsDir           string                    `json:"reservedArtifactsDir"`
		RootURL                        string                    `json:"rootURL"`
		RunAfterUserCreation           string                    `json:"runAfterUserCreation"`
		SentryProject                  string                    `json:"sentryProject"`
		ShutdownMachineOnIdle          bool                      `json:"shutdownMachineOnIdle"`
		ShutdownMachineOnInternalError bool                      `json:"shutdownMachineOnInternalError"`
		SigningKeysDir                 string                    `json:"signingKeysDir,omitempty"`
		TaskclusterProxyExecutable     string                    `json:"taskclusterProxyExecutable"`
		TaskclusterProxyPort           uint16                    `json:"taskclusterProxyPort"`
		TasksDir                       string                    `json:"tasksDir"`
		WorkerGroup                    string                    `json:"workerGroup"`
		WorkerID                       string                    `json:"workerId"`
		WorkerLocation                 string                    `json:"workerLocation,omitempty"`
		WorkerType                     string                    `json:"workerType"`
		WorkerTypeMetadata             map[string]any            `json:"workerTypeMetadata"`
		WSTAudience                    string                    `json:"wstAudience"`
		WSTServerURL                   string                    `json:"wstServerURL"`
	}

	PrivateConfig struct {
		AccessToken string `json:"accessToken"`
		Certificate string `json:"certificate"`
	}

	MissingConfigError struct {
		Setting string
	}
)

func (c *Config) String() string {
	// This json.Marshal call won't sort all inherited properties
	// alphabetically, since it sorts properties within each nested struct, but
	// concatenates the results from each of the nested structs together.
	// Therefore we need to flatten the data structure first before marshaling
	// into json in order to have all properties sorted alphabetically. We do
	// this by first marshaling to json, then unmarshaling to an any
	// (so that the structure is flattened), and then finally marshaling back
	// to json. Whew.
	j, err := json.Marshal(&c.PublicConfig)
	if err != nil {
		panic(err)
	}
	var data any
	err = json.Unmarshal(j, &data)
	if err != nil {
		panic(err)
	}

	j, err = json.MarshalIndent(data, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(j)
}

func (c *Config) Validate() error {
	// TODO: we should be using json schema here

	fields := []struct {
		value      any
		name       string
		disallowed any
	}{
		{value: c.AccessToken, name: "accessToken", disallowed: ""},
		{value: c.CachesDir, name: "cachesDir", disallowed: ""},
		{value: c.ClientID, name: "clientId", disallowed: ""},
		{value: c.DownloadsDir, name: "downloadsDir", disallowed: ""},
		{value: c.LiveLogExecutable, name: "livelogExecutable", disallowed: ""},
		{value: c.ProvisionerID, name: "provisionerId", disallowed: ""},
		{value: c.ReservedArtifactsDir, name: "reservedArtifactsDir", disallowed: ""},
		{value: c.RootURL, name: "rootURL", disallowed: ""},
		{value: c.TasksDir, name: "tasksDir", disallowed: ""},
		{value: c.WorkerGroup, name: "workerGroup", disallowed: ""},
		{value: c.WorkerID, name: "workerId", disallowed: ""},
		{value: c.WorkerType, name: "workerType", disallowed: ""},
	}

	for _, f := range fields {
		if reflect.DeepEqual(f.value, f.disallowed) {
			return MissingConfigError{Setting: f.name}
		}
	}

	// The ed25519 Chain of Trust signing key can be given explicitly, or
	// found in signingKeysDir. Only the Chain of Trust feature uses it.
	if c.EnableChainOfTrust && c.Ed25519SigningKeyLocation == "" && c.SigningKeysDir == "" {
		return fmt.Errorf("config setting \"ed25519SigningKeyLocation\" or \"signingKeysDir\" must be defined")
	}

	if c.Capacity == 0 {
		return fmt.Errorf("capacity must be at least 1 (got 0)")
	}
	if err := c.ValidatePreloadedDirectoryCaches(); err != nil {
		return err
	}

	// Validate port configuration for concurrent task execution
	if err := c.ValidatePortConfiguration(); err != nil {
		return err
	}

	// all required config set!
	return nil
}

// PortsPerTask is the number of ports allocated per concurrent task slot.
// Used for port spacing validation. The 4 ports are: LiveLog PUT, LiveLog GET,
// Interactive, TaskclusterProxy.
const PortsPerTask = 4

// ValidatePortConfiguration checks that port ranges don't overlap.
// Each concurrent task slot uses an offset of PortsPerTask (4) ports from the
// base; the validation ensures base ports are spaced far enough apart to
// avoid collisions across slots.
//
// Even at capacity=1 we validate the four feature ports against each other
// (e.g. livelogPortBase == taskclusterProxyPort would collide at bind time);
// only the inter-slot spacing checks are skipped when capacity=1, because
// there is only a single slot.
func (c *Config) ValidatePortConfiguration() error {
	// At capacity=1 only the base port itself is allocated per feature,
	// so each "range" is the bare port. With higher capacity, each
	// range spans PortsPerTask * (capacity-1) extra ports.
	// Use uint32 to avoid uint16 overflow when base ports are near 65535.
	maxOffset := uint32(c.Capacity-1) * uint32(PortsPerTask)

	// Define port ranges: [start, end] inclusive
	type portRange struct {
		name  string
		start uint32
		end   uint32
	}

	portRanges := []portRange{}
	if c.EnableLiveLog {
		// LiveLog uses 2 consecutive ports (GET and PUT)
		portRanges = append(portRanges, portRange{
			name:  "livelogPortBase",
			start: uint32(c.LiveLogPortBase),
			end:   uint32(c.LiveLogPortBase) + maxOffset + 1,
		})
	}
	if c.EnableInteractive {
		// Interactive uses 1 port per slot
		portRanges = append(portRanges, portRange{
			name:  "interactivePort",
			start: uint32(c.InteractivePort),
			end:   uint32(c.InteractivePort) + maxOffset,
		})
	}
	if c.EnableTaskclusterProxy {
		// TaskclusterProxy uses 1 port per slot
		portRanges = append(portRanges, portRange{
			name:  "taskclusterProxyPort",
			start: uint32(c.TaskclusterProxyPort),
			end:   uint32(c.TaskclusterProxyPort) + maxOffset,
		})
	}

	// Check that no range exceeds the valid port range
	for _, r := range portRanges {
		if r.end > 65535 {
			return fmt.Errorf(
				"port range for %s exceeds maximum port number with capacity=%d: %s needs ports %d-%d but max port is 65535; "+
					"use a lower base port or reduce capacity",
				r.name, c.Capacity, r.name, r.start, r.end,
			)
		}
	}

	if len(portRanges) < 2 {
		return nil
	}

	// Check for overlaps between all pairs of ranges
	for i := range portRanges {
		for j := i + 1; j < len(portRanges); j++ {
			r1, r2 := portRanges[i], portRanges[j]
			// Ranges overlap if: r1.start <= r2.end && r2.start <= r1.end
			if r1.start <= r2.end && r2.start <= r1.end {
				len1 := int(r1.end-r1.start) + 1
				len2 := int(r2.end-r2.start) + 1
				if len2 > len1 {
					len1 = len2
				}
				return fmt.Errorf(
					"port range overlap detected with capacity=%d: %s [%d-%d] overlaps with %s [%d-%d]; "+
						"ensure base ports are spaced at least %d apart "+
						"(configured: livelogPortBase=%d, interactivePort=%d, taskclusterProxyPort=%d)",
					c.Capacity, r1.name, r1.start, r1.end, r2.name, r2.start, r2.end,
					len1,
					c.LiveLogPortBase, c.InteractivePort, c.TaskclusterProxyPort,
				)
			}
		}
	}

	return nil
}

func (err MissingConfigError) Error() string {
	return "Config setting \"" + err.Setting + "\" has not been defined"
}

func (c *Config) Credentials() *tcclient.Credentials {
	c.credsMutex.Lock()
	creds := &tcclient.Credentials{
		AccessToken: c.AccessToken,
		ClientID:    c.ClientID,
		Certificate: c.Certificate,
	}
	c.credsMutex.Unlock()
	return creds
}

func (c *Config) UpdateCredentials(creds *tcclient.Credentials) {
	c.credsMutex.Lock()
	c.ClientID = creds.ClientID
	c.AccessToken = creds.AccessToken
	c.Certificate = creds.Certificate
	log.Printf("Using new worker credentials with clientId %s", creds.ClientID)
	c.credsMutex.Unlock()
}

type File struct {
	Path string
}

func (cf *File) UpdateConfig(c *Config) error {
	log.Printf("Loading generic-worker config file '%v'...", cf.Path)
	configData, err := os.ReadFile(cf.Path)
	if err != nil {
		return err
	}
	buffer := bytes.NewBuffer(configData)
	decoder := json.NewDecoder(buffer)
	decoder.DisallowUnknownFields()
	var newConfig Config
	err = decoder.Decode(&newConfig)
	if err != nil {
		// An error here is serious - it means the file existed but was invalid
		return fmt.Errorf("Error unmarshaling generic worker config file %v as JSON: %v", cf.Path, err)
	}
	err = c.MergeInJSON(configData, func(a map[string]any) map[string]any {
		return a
	})
	if err != nil {
		return fmt.Errorf("Error overlaying config file %v on top of defaults: %v", cf.Path, err)
	}
	return nil
}
