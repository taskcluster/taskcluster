package genericworker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/cfg"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/perms"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/run"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/trust"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/worker/worker"
	"github.com/taskcluster/taskcluster/v119/tools/workerproto"
)

type genericworkerConfig struct {
	Path         string `workerimpl:",optional"`
	Service      string `workerimpl:",optional"`
	ProtocolPipe string `workerimpl:",optional"`
	ConfigPath   string
}

type genericworker struct {
	runnercfg *cfg.RunnerConfig
	wicfg     genericworkerConfig
	runMethod runMethod
}

func (d *genericworker) ConfigureRun(state *run.State) error {
	state.Lock()
	defer state.Unlock()

	var err error

	// copy some values from the provider metadata, if they are set; if not,
	// generic-worker will fall back to defaults
	for cfg, md := range map[string]string{
		// generic-worker config : providerMetadata
		"publicIP":         "public-ipv4",
		"privateIP":        "local-ipv4",
		"instanceType":     "instance-type",
		"instanceID":       "instance-id",
		"region":           "region",
		"availabilityZone": "availability-zone",
	} {
		v, ok := state.ProviderMetadata[md]
		if ok {
			state.WorkerConfig, err = state.WorkerConfig.Set(cfg, v)
			if err != nil {
				return err
			}
		} else {
			log.Printf("provider metadata %s not available; not setting config %s", md, cfg)
		}
	}

	workerLocationJson, err := json.Marshal(state.WorkerLocation)
	if err != nil {
		return fmt.Errorf("error encoding worker location: %v", err)
	}

	state.WorkerConfig, err = state.WorkerConfig.Set("workerLocation", string(workerLocationJson))
	if err != nil {
		return fmt.Errorf("could not set worker location in the worker config: %v", err)
	}

	set := func(key, value string) {
		var err error
		// only programming errors can cause this to fail
		state.WorkerConfig, err = state.WorkerConfig.Set(key, value)
		if err != nil {
			panic(err)
		}
	}

	// merge provider metadata into workerTypeMetadata property
	c, err := cfg.NewWorkerConfig().Set("workerTypeMetadata", state.ProviderMetadata)
	if err != nil {
		panic(err)
	}
	state.WorkerConfig = state.WorkerConfig.Merge(c)

	// split to workerType and provisionerId
	splitWorkerPoolID := strings.SplitAfterN(state.WorkerPoolID, "/", 2)

	// ensure that the workerPoolID has a slash in it
	if len(splitWorkerPoolID) != 2 {
		return fmt.Errorf("workerPoolID %q does not contain a slash", state.WorkerPoolID)
	}

	// required settings
	// see https://docs.taskcluster.net/docs/reference/workers/generic-worker/installing#set-up-your-env
	set("rootURL", state.RootURL)
	set("clientId", state.Credentials.ClientID)
	set("accessToken", state.Credentials.AccessToken)
	set("provisionerId", splitWorkerPoolID[0][:len(splitWorkerPoolID[0])-1])
	set("workerType", splitWorkerPoolID[1])
	set("workerGroup", state.WorkerGroup)
	set("workerId", state.WorkerID)

	// optional settings
	if state.Credentials.Certificate != "" {
		set("certificate", state.Credentials.Certificate)
	}

	return nil
}

func (d *genericworker) UseCachedRun(state *run.State) error {
	return nil
}

// writeConfig writes out generic-worker's config file, which holds the
// worker's credentials, readable only by the current user (and, on Windows,
// by Local System and Administrators, as the generic-worker service may run
// as another account).
func (d *genericworker) writeConfig(state *run.State) error {
	content, err := json.MarshalIndent(state.WorkerConfig, "", "  ")
	if err != nil {
		return fmt.Errorf("error constructing worker config: %v", err)
	}
	err = perms.WritePrivateFileForService(d.wicfg.ConfigPath, content)
	if err != nil {
		return fmt.Errorf("error writing worker config to %s: %v", d.wicfg.ConfigPath, err)
	}
	return nil
}

func (d *genericworker) StartWorker(state *run.State) (workerproto.Transport, error) {
	state.Lock()
	defer state.Unlock()

	// checked at startup too; again here, just before it is used, now that
	// the worker pool's files are in place
	if err := d.checkTrusted(false); err != nil {
		return nil, err
	}

	err := d.writeConfig(state)
	if err != nil {
		return nil, err
	}

	if (d.wicfg.Path != "" && d.wicfg.Service != "") || (d.wicfg.Path == "" && d.wicfg.Service == "") {
		return nil, fmt.Errorf("specify exactly one of worker.path and worker.windowsService")
	}
	if d.wicfg.Path != "" {
		d.runMethod, err = newCmdRunMethod()
	} else {
		d.runMethod, err = newServiceRunMethod()
	}
	if err != nil {
		return nil, err
	}

	return d.runMethod.start(d, state)
}

// CheckTrusted checks, at startup, that nobody else can change the
// generic-worker binary that will be started (with worker.service, the
// service's program and, for NSSM, the program it runs), or the directory
// its config is written to. Paths that don't exist yet are skipped, since
// the worker pool's files may provide them; StartWorker checks everything
// again just before starting generic-worker.
func (d *genericworker) CheckTrusted() error {
	return d.checkTrusted(true)
}

func (d *genericworker) checkTrusted(allowMissing bool) error {
	if trust.Disabled {
		return nil
	}
	skip := func(path string) bool {
		if !allowMissing {
			return false
		}
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			log.Printf("%v doesn't exist yet; checking it before starting generic-worker", path)
			return true
		}
		return false
	}
	configDir := filepath.Dir(d.wicfg.ConfigPath)
	if !skip(configDir) {
		if err := trust.CheckDir(configDir); err != nil {
			return fmt.Errorf("directory of worker.configPath must be changeable only by root or administrators: %w", err)
		}
	}
	var programs []string
	switch {
	case d.wicfg.Path != "":
		programs = []string{d.wicfg.Path}
	case d.wicfg.Service != "":
		var err error
		if programs, err = servicePrograms(d.wicfg.Service); err != nil {
			return err
		}
	}
	// with neither set, StartWorker reports the missing setting
	for _, program := range programs {
		if filepath.IsAbs(program) && skip(program) {
			continue
		}
		if err := trust.CheckProgram(program); err != nil {
			return fmt.Errorf("generic-worker binary %v must be changeable only by root or administrators: %w", program, err)
		}
	}
	return nil
}

func (d *genericworker) SetProtocol(proto *workerproto.Protocol) {
}

func (d *genericworker) Wait() error {
	return d.runMethod.wait()
}

func New(runnercfg *cfg.RunnerConfig) (worker.Worker, error) {
	rv := genericworker{runnercfg, genericworkerConfig{}, nil}
	err := runnercfg.WorkerImplementation.Unpack(&rv.wicfg)
	if err != nil {
		return nil, err
	}
	if rv.wicfg.ConfigPath == "" {
		return nil, fmt.Errorf("worker.configPath must not be empty")
	}
	return &rv, nil
}

func Usage() string {
	return strings.ReplaceAll(`

The "generic-worker" worker implementation starts generic-worker
(https://github.com/taskcluster/taskcluster/workers/generic-worker). It takes the following
values in the 'worker' section of the runner configuration:

`+"```yaml"+`
worker:
	implementation: generic-worker
	# path to the root of the generic-worker executable
	# can also be a wrapper script to which args will be passed
	path: /usr/local/bin/generic-worker
	# (Windows only) service name to start
	service: "Generic Worker"
	# (Windows only) named pipe (\\.\pipe\<something>) with which generic-worker
	# will communicate with worker-runner; default value is as shown here:
	protocolPipe: \\.\pipe\generic-worker
	# path where worker-runner should write the generated
	# generic-worker configuration.
	configPath: /etc/taskcluster/generic-worker/config.yaml
`+"```"+`

On Linux, specify only |implementation|, |path|, and |configPath|.

On Windows, worker-runner can start generic-worker in two ways: as a service, or as a child process.

To run generic-worker as a service, specify |implementation|, |service| and |configPath|, and ensure that the |configPath| matches the |--config| path configured within the service definition.
See [Deployment](/docs/reference/workers/worker-runner/deployment).
In most cases, |protocolPipe| can be omitted to use the default value.
This would only need to be overridden if multiple copies of generic-worker are running on the same host.

To run generic-worker as a child process, specify |implementation|, |path| and |configPath|.
In this case, |protocolPipe| is not used.
`, "|", "`")
}
