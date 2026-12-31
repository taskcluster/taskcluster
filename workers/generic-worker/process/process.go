package process

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/mem"
)

var (
	Headless bool = false
)

func (r *Result) Succeeded() bool {
	return r.SystemError == nil && r.ExitError == nil && !r.Aborted
}

type (
	Result struct {
		SystemError error
		ExitError   *exec.ExitError
		Duration    time.Duration
		Aborted     bool
		KernelTime  time.Duration
		UserTime    time.Duration
		Usage       *ResourceUsage
		ExitCode    int
		Pid         int
	}

	ResourceUsage struct {
		AverageAvailableSystemMemory uint64
		AverageSystemMemoryUsed      uint64
		PeakSystemMemoryUsed         uint64
		TotalSystemMemory            uint64
	}
)

type resultMarshalJSON struct {
	SystemError        any             `json:"SystemError"`
	SystemErrorMessage *string         `json:"SystemErrorMessage,omitempty"`
	ExitError          *exec.ExitError `json:"ExitError"`
	Duration           time.Duration   `json:"Duration"`
	Aborted            bool            `json:"Aborted"`
	KernelTime         time.Duration   `json:"KernelTime"`
	UserTime           time.Duration   `json:"UserTime"`
	Usage              *ResourceUsage  `json:"Usage"`
	ExitCode           int             `json:"ExitCode"`
	Pid                int             `json:"Pid"`
}

type resultUnmarshalJSON struct {
	SystemError        json.RawMessage `json:"SystemError"`
	SystemErrorMessage *string         `json:"SystemErrorMessage"`
	ExitError          *exec.ExitError `json:"ExitError"`
	Duration           time.Duration   `json:"Duration"`
	Aborted            bool            `json:"Aborted"`
	KernelTime         time.Duration   `json:"KernelTime"`
	UserTime           time.Duration   `json:"UserTime"`
	Usage              *ResourceUsage  `json:"Usage"`
	ExitCode           int             `json:"ExitCode"`
	Pid                int             `json:"Pid"`
}

// MarshalJSON encodes Result using a wire format compatible with both old and
// new launch agents/workers. Old clients decode SystemError into an `error`
// interface, which only accepts JSON null, so the error text is carried in the
// additive SystemErrorMessage field instead.
func (r Result) MarshalJSON() ([]byte, error) {
	out := resultMarshalJSON{
		SystemError: nil,
		ExitError:   r.ExitError,
		Duration:    r.Duration,
		Aborted:     r.Aborted,
		KernelTime:  r.KernelTime,
		UserTime:    r.UserTime,
		Usage:       r.Usage,
		ExitCode:    r.ExitCode,
		Pid:         r.Pid,
	}
	if r.SystemError != nil {
		msg := r.SystemError.Error()
		out.SystemErrorMessage = &msg
	}
	return json.Marshal(out)
}

// UnmarshalJSON decodes both the new wire format and legacy launch-agent
// Result JSON (where SystemError could be an object, string, or null).
func (r *Result) UnmarshalJSON(data []byte) error {
	var in resultUnmarshalJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	r.ExitError = in.ExitError
	r.Duration = in.Duration
	r.Aborted = in.Aborted
	r.KernelTime = in.KernelTime
	r.UserTime = in.UserTime
	r.Usage = in.Usage
	r.ExitCode = in.ExitCode
	r.Pid = in.Pid

	switch {
	case in.SystemErrorMessage != nil:
		r.SystemError = errors.New(*in.SystemErrorMessage)
	case len(in.SystemError) > 0 && string(in.SystemError) != "null":
		var msg string
		if err := json.Unmarshal(in.SystemError, &msg); err == nil {
			r.SystemError = errors.New(msg)
		} else {
			r.SystemError = errors.New(string(in.SystemError))
		}
	default:
		r.SystemError = nil
	}
	return nil
}

// ExitCode returns the exit code, or
//
//	-1 if the process has not exited
//	-2 if the process crashed
//	-3 it could not be established what happened
//	-4 if process was aborted
func (r *Result) SetExitCode() {
	log.Print("Setting exit code")
	c := func() int {
		if r.Aborted {
			return -4
		}
		if r.SystemError != nil {
			return -2
		}
		if r.ExitError == nil {
			return 0
		}
		if status, ok := r.ExitError.Sys().(syscall.WaitStatus); ok {
			return status.ExitStatus() // -1 if not exited
		}
		return -3
	}()
	r.ExitCode = c
}

func (c *Command) Execute() *Result {
	if c.ResourceMonitor != nil {
		usageChan := make(chan *ResourceUsage, 1)
		usageMeasurementsDone := make(chan struct{})

		go c.ResourceMonitor(usageChan, usageMeasurementsDone)

		defer func() {
			close(usageMeasurementsDone)
			c.result.Usage = <-usageChan
		}()
	}

	c.mutex.Lock()
	c.result = &Result{}
	// Kill closes c.abort before taking c.mutex, so if it was called before
	// this point, don't start the process at all. If it is called after this
	// point, it waits for c.mutex, and then kills the started process.
	select {
	case <-c.abort:
		c.result.SystemError = fmt.Errorf("process aborted")
		c.result.Aborted = true
		c.mutex.Unlock()
		return c.result
	default:
	}
	started := time.Now()
	err := c.Start()
	c.mutex.Unlock()
	if err != nil {
		c.result.SystemError = err
		return c.result
	}

	exitErr := make(chan error, 1)
	// wait for command to complete in separate go routine, so we can handle task abortion in parallel to command termination
	go func() {
		waitErr := c.Wait()
		exitErr <- waitErr
	}()

	select {
	case err = <-exitErr:
		if err != nil {
			if exiterr, ok := err.(*exec.ExitError); ok {
				c.result.ExitError = exiterr
			} else {
				c.result.SystemError = err
			}
		}
		if c.ProcessState != nil {
			c.result.UserTime = c.ProcessState.UserTime()
			c.result.KernelTime = c.ProcessState.SystemTime()
			c.result.SetExitCode()
		}
	case <-c.abort:
		c.mutex.Lock()
		c.result.SystemError = fmt.Errorf("process aborted")
		c.result.Aborted = true
		c.mutex.Unlock()
	}

	finished := time.Now()
	// Round(0) forces wall time calculation instead of monotonic time in case machine slept etc
	c.result.Duration = finished.Round(0).Sub(started)
	return c.result
}

// Aborted returns a channel that is closed when Kill is called, even if the
// process hasn't started.
func (c *Command) Aborted() <-chan struct{} {
	return c.abort
}

func (c *Command) String() string {
	return fmt.Sprintf("%q", c.Args)
}

func (r *Result) String() string {
	var usageStr string
	if r.Usage != nil && r.Usage.TotalSystemMemory > 0 {
		usageStr = fmt.Sprintf(" Average Available System Memory: %v\n"+
			"      Average System Memory Used: %v\n"+
			"         Peak System Memory Used: %v\n"+
			"             Total System Memory: %v\n",
			FormatMemoryString(r.Usage.AverageAvailableSystemMemory),
			FormatMemoryString(r.Usage.AverageSystemMemoryUsed),
			FormatMemoryString(r.Usage.PeakSystemMemoryUsed),
			FormatMemoryString(r.Usage.TotalSystemMemory),
		)
	}
	if r.Aborted {
		return fmt.Sprintf("Command ABORTED after %v: %v\n%v", r.Duration, r.SystemError, usageStr)
	}
	if r.SystemError != nil {
		return fmt.Sprintf("System error executing command: %v", r.SystemError)
	}
	return fmt.Sprintf(""+
		"                       Exit Code: %v\n"+
		"                       User Time: %v\n"+
		"                     Kernel Time: %v\n"+
		"                       Wall Time: %v\n%v"+
		"                          Result: %v",
		r.ExitCode,
		r.UserTime,
		r.KernelTime,
		r.Duration,
		usageStr,
		r.Verdict(),
	)
}

func (r *Result) Verdict() string {
	switch {
	case r.Aborted:
		return "ABORTED"
	case r.ExitError == nil:
		return "SUCCEEDED"
	default:
		return "FAILED"
	}
}

func (c *Command) DirectOutput(writer io.Writer) {
	c.Stdout = writer
	c.Stderr = writer
}

// FormatMemoryString formats a memory size in bytes into a human-readable string.
// The function returns a string with the value formatted to two decimal places
// and appended with the appropriate unit: "B" for bytes, "KiB" for kibibyte,
// "MiB" for mebibyte, or "GiB" for gibibyte.
func FormatMemoryString(bytes uint64) string {
	val := float64(bytes)
	if val < 1024 {
		return fmt.Sprintf("%f B", val)
	} else if val < 1024*1024 {
		kb := val / 1024
		return fmt.Sprintf("%.2f KiB", kb)
	} else if val < 1024*1024*1024 {
		mb := val / (1024 * 1024)
		return fmt.Sprintf("%.2f MiB", mb)
	} else {
		gb := val / (1024 * 1024 * 1024)
		return fmt.Sprintf("%.2f GiB", gb)
	}
}

// MonitorResources returns a function that monitors the system's memory usage at 500ms
// intervals while a command is executing.
// It tracks peak memory used, total memory available, and calculates the average memory used.
// If memory usage exceeds maxMemoryUsagePercent and available memory is less than
// minAvailableMemoryBytes for longer than allowedHighMemoryDurationSecs seconds,
// it calls the provided abort function. After the abort function is called, the monitoring stops.
// The function sends the collected ResourceUsage data through usageChan when monitoring stops.
// The monitoring can also be stopped by sending a signal through usageMeasurementsDone.
func MonitorResources(
	minAvailableMemoryBytes,
	maxMemoryUsagePercent uint64,
	allowedHighMemoryDuration time.Duration,
	disableOOMProtection bool,
	warn func(string, ...any),
	abort func(),
) func(chan *ResourceUsage, chan struct{}) {
	return func(usageChan chan *ResourceUsage, usageMeasurementsDone chan struct{}) {
		var numOfMeasurements, totalAvailableMemory, totalMemoryUsed uint64
		previouslyWarned := false
		usage := new(ResourceUsage)
		ticker := time.NewTicker(500 * time.Millisecond)
		var highMemoryStartTime time.Time

		defer func() {
			ticker.Stop()
			if numOfMeasurements > 0 {
				usage.AverageAvailableSystemMemory = totalAvailableMemory / numOfMeasurements
				usage.AverageSystemMemoryUsed = totalMemoryUsed / numOfMeasurements
			}
			usageChan <- usage
		}()

		for {
			select {
			case <-ticker.C:
				if vm, err := mem.VirtualMemory(); err == nil {
					numOfMeasurements++

					if vm.Used > usage.PeakSystemMemoryUsed {
						usage.PeakSystemMemoryUsed = vm.Used
					}
					if usage.TotalSystemMemory == 0 {
						usage.TotalSystemMemory = vm.Total
					}
					totalMemoryUsed += vm.Used
					totalAvailableMemory += vm.Available

					// if memory used is greater than maxMemoryUsagePercent
					// and available memory is less than minAvailableMemoryBytes,
					// then kill the process after allowedHighMemoryDuration has passed
					if vm.UsedPercent > float64(maxMemoryUsagePercent) && vm.Available < minAvailableMemoryBytes {
						if highMemoryStartTime.IsZero() {
							highMemoryStartTime = time.Now()
						}
						if time.Since(highMemoryStartTime) > allowedHighMemoryDuration {
							if disableOOMProtection {
								if !previouslyWarned {
									warn(
										"Memory usage above %d%% and available memory less than %v persisted for over %v!",
										maxMemoryUsagePercent,
										FormatMemoryString(minAvailableMemoryBytes),
										allowedHighMemoryDuration,
									)
									warn("OOM protections are disabled, continuing task...")
									previouslyWarned = true
								}
							} else {
								warn(
									"Memory usage above %d%% and available memory less than %v persisted for over %v!",
									maxMemoryUsagePercent,
									FormatMemoryString(minAvailableMemoryBytes),
									allowedHighMemoryDuration,
								)
								abort()
								return
							}
						}
					} else {
						highMemoryStartTime = time.Time{}
						previouslyWarned = false
					}
				}
			case <-usageMeasurementsDone:
				return
			}
		}
	}
}
