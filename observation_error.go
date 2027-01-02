package netdisco

import "errors"

// ObservationStep identifies the resource read that failed.
type ObservationStep string

// Observation steps correspond to the scoped reads in State and Observe.
const (
	ObservationStepUnknown         ObservationStep = ""
	ObservationStepDevice          ObservationStep = "device"
	ObservationStepPort            ObservationStep = "port"
	ObservationStepProperties      ObservationStep = "properties"
	ObservationStepAggregateMaster ObservationStep = "aggregate_master"
	ObservationStepNeighbor        ObservationStep = "neighbor"
	ObservationStepVLANs           ObservationStep = "port_vlans"
	ObservationStepNodes           ObservationStep = "nodes"
)

// String returns the diagnostic name of the step.
func (s ObservationStep) String() string { return string(s) }

// Valid reports whether the step identifies a known resource.
func (s ObservationStep) Valid() bool {
	switch s {
	case ObservationStepDevice, ObservationStepPort, ObservationStepProperties,
		ObservationStepAggregateMaster, ObservationStepNeighbor, ObservationStepVLANs, ObservationStepNodes:
		return true
	case ObservationStepUnknown:
		return false
	}
	return false
}

// ObservationError describes one failed resource read. Shared means a batch
// discarded every observation of the device. In that case Prior retains any
// earlier independent failure of this port. Use IsNotFound on Prior to inspect
// that failure separately. Both causes remain available to errors.Is and As.
type ObservationError struct {
	Step   ObservationStep
	Shared bool
	Err    error `json:"-"`
	Prior  error `json:"-"`
}

// Error describes the failed step without rendering the request or response.
func (e *ObservationError) Error() string {
	return "netdisco: port observation failed at " + e.Step.String()
}

// Unwrap exposes the current failure first, followed by any local failure.
func (e *ObservationError) Unwrap() error {
	if e.Prior == nil {
		return e.Err
	}
	return errors.Join(e.Err, e.Prior)
}

func (e *ObservationError) resourceAbsent() bool {
	return e != nil && !e.Shared && e.Step == ObservationStepPort && IsNotFound(e.Err)
}

// A device-wide failure can occur before the loop reaches a duplicate of a
// failed port. Recover those earlier failures by exact name for every slot.
func invalidateObservations(refs []PortRef, indices []int, out []PortObservationResult, err error) {
	prior := make(map[string]error)
	for _, i := range indices {
		if out[i].Err != nil {
			prior[refs[i].name] = out[i].Err
		}
	}
	failed, ok := errors.AsType[*ObservationError](err)
	for _, i := range indices {
		shared := &ObservationError{Shared: true, Err: err, Prior: prior[refs[i].name]}
		if ok {
			shared.Step, shared.Err = failed.Step, failed.Err
		}
		out[i] = PortObservationResult{Err: shared}
	}
}
