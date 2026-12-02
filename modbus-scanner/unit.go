package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	defaultUnitWorkers = 4
	maxUnitWorkers     = 8
	defaultUnitPacing  = 20 * time.Millisecond
	gatewayPacing      = 100 * time.Millisecond
)

// unitProbeSequence is used only after an illegal-function response. Timeouts
// and other failures are not multiplied into four requests per unit.
var unitProbeSequence = []byte{
	fcReadHoldingRegisters,
	fcReadInputRegisters,
	fcReadCoils,
	fcReadDiscreteInputs,
}

type unitResult struct {
	Unit      byte
	Kind      outcomeKind
	Exception byte
	FC        byte
	Latency   time.Duration
	Detail    string
}

type unitScanOptions struct {
	Workers int
	Timeout time.Duration
	Pacing  time.Duration
}

func (o *unitScanOptions) normalize() {
	if o.Workers <= 0 {
		o.Workers = defaultUnitWorkers
	}
	if o.Workers > maxUnitWorkers {
		o.Workers = maxUnitWorkers
	}
	if o.Timeout <= 0 {
		o.Timeout = defaultProbeTimeout
	}
	if o.Pacing < 0 {
		o.Pacing = 0
	} else if o.Pacing == 0 {
		o.Pacing = defaultUnitPacing
	}
}

func unitIDs() []byte {
	ids := make([]byte, 0, 248)
	for id := minUnitID; id <= maxUnitID; id++ {
		ids = append(ids, id)
	}
	ids = append(ids, fallbackUnitID)
	return ids
}

func scanUnits(ctx context.Context, ip string, port int, opts unitScanOptions, onResult func(unitResult), onProgress func(done, total int)) []unitResult {
	opts.normalize()
	ids := unitIDs()
	jobs := make(chan byte)
	results := make(chan unitResult, opts.Workers*2)
	var wg sync.WaitGroup

	worker := func() {
		defer wg.Done()
		client := newModbusClient(ip, port, opts.Timeout)
		defer client.close()
		for id := range jobs {
			if ctx.Err() != nil {
				return
			}
			res := probeUnit(ctx, client, id)
			select {
			case results <- res:
			case <-ctx.Done():
				return
			}
			wait := opts.Pacing
			if res.Kind == outcomeGateway {
				wait += gatewayPacing
			}
			if wait > 0 {
				select {
				case <-time.After(wait):
				case <-ctx.Done():
					return
				}
			}
		}
	}
	for i := 0; i < opts.Workers; i++ {
		wg.Add(1)
		go worker()
	}

	go func() {
		defer close(jobs)
		for _, id := range ids {
			select {
			case jobs <- id:
			case <-ctx.Done():
				return
			}
		}
	}()

	var out []unitResult
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(results)
		close(done)
	}()

	count := 0
	for res := range results {
		count++
		out = append(out, res)
		if onResult != nil {
			onResult(res)
		}
		if onProgress != nil {
			onProgress(count, len(ids))
		}
	}
	<-done
	return out
}

func probeUnit(ctx context.Context, client *modbusClient, id byte) unitResult {
	var last readOutcome
	for i, fc := range unitProbeSequence {
		out := client.read(ctx, id, fc, 0, 1)
		last = out
		if out.Kind == outcomeUnsupported && i+1 < len(unitProbeSequence) {
			continue
		}
		break
	}
	res := unitResult{
		Unit:      id,
		Kind:      last.Kind,
		Exception: last.Exception,
		FC:        last.FC,
		Latency:   last.Latency,
	}
	switch last.Kind {
	case outcomeOK:
		res.Detail = fmt.Sprintf("FC%02d read OK", last.FC)
	case outcomeException, outcomeGateway, outcomeBusy, outcomeUnsupported:
		res.Detail = fmt.Sprintf("FC%02d exception %s", last.FC, exceptionText(last.Exception))
	default:
		res.Detail = last.Kind.String()
	}
	return res
}
