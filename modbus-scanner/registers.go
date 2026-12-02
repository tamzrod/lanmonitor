package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// addrState is the per-address state shown on the map.
type addrState uint8

const (
	stateUnscanned addrState = iota
	stateInProgress
	stateValid
	stateIllegal
	stateTimeout
	stateError
	stateUnsupported
)

func (s addrState) terminal() bool {
	switch s {
	case stateValid, stateIllegal, stateTimeout, stateError, stateUnsupported:
		return true
	default:
		return false
	}
}

func (s addrState) String() string {
	switch s {
	case stateUnscanned:
		return "unscanned"
	case stateInProgress:
		return "in progress"
	case stateValid:
		return "valid"
	case stateIllegal:
		return "illegal"
	case stateTimeout:
		return "timeout"
	case stateError:
		return "error"
	case stateUnsupported:
		return "unsupported"
	default:
		return "unknown"
	}
}

type scanError uint8

const (
	scanErrNone scanError = iota
	scanErrTimeout
	scanErrBusy
	scanErrGateway
	scanErrMalformed
	scanErrMismatch
	scanErrDisconnected
	scanErrRefused
	scanErrUnsupported
	scanErrProtocol
	scanErrBudget
	scanErrCancelled
)

func (e scanError) String() string {
	switch e {
	case scanErrNone:
		return ""
	case scanErrTimeout:
		return "timeout"
	case scanErrBusy:
		return "server busy"
	case scanErrGateway:
		return "gateway error"
	case scanErrMalformed:
		return "malformed response"
	case scanErrMismatch:
		return "mismatched response"
	case scanErrDisconnected:
		return "disconnected"
	case scanErrRefused:
		return "connection refused"
	case scanErrUnsupported:
		return "unsupported function"
	case scanErrProtocol:
		return "protocol error"
	case scanErrBudget:
		return "request budget exhausted"
	case scanErrCancelled:
		return "cancelled"
	default:
		return "error"
	}
}

type registerScanConfig struct {
	IP         string
	Port       int
	Unit       byte
	FC         byte
	Workers    int
	Timeout    time.Duration
	Pacing     time.Duration
	RetryBase  time.Duration
	MaxRetries int
	Budget     int
	// Limit and BlockSize are test and diagnostic overrides. Zero means the
	// full 65536 address space and the protocol block limit.
	Limit     int
	BlockSize int
}

const (
	defaultScanTimeout    = 1 * time.Second
	defaultScanPacing     = 10 * time.Millisecond
	defaultScanRetryBase  = 50 * time.Millisecond
	defaultScanRetries    = 2
	defaultScanBudget     = 250000
	maxScanWorkers        = 16
	maxScanRetryBaseLimit = 2 * time.Second
)

func (c *registerScanConfig) normalize() error {
	if !isReadFunction(c.FC) {
		return errInvalidFunction
	}
	if c.Workers <= 0 {
		c.Workers = 1
	}
	if c.Workers > maxScanWorkers {
		c.Workers = maxScanWorkers
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultScanTimeout
	}
	if c.Pacing < 0 {
		c.Pacing = 0
	} else if c.Pacing == 0 {
		c.Pacing = defaultScanPacing
	}
	if c.RetryBase <= 0 {
		c.RetryBase = defaultScanRetryBase
	}
	if c.RetryBase > maxScanRetryBaseLimit {
		c.RetryBase = maxScanRetryBaseLimit
	}
	if c.MaxRetries < 0 {
		c.MaxRetries = 0
	}
	if c.MaxRetries == 0 {
		c.MaxRetries = defaultScanRetries
	}
	if c.Budget <= 0 {
		c.Budget = defaultScanBudget
	}
	if c.Limit <= 0 || c.Limit > addressCount {
		c.Limit = addressCount
	}
	if c.BlockSize <= 0 || c.BlockSize > maxQuantity(c.FC) {
		c.BlockSize = maxQuantity(c.FC)
	}
	return nil
}

type scanBlock struct {
	offset  int
	count   int
	attempt int
}

type blockResult struct {
	block scanBlock
	out   readOutcome
}

type registerScan struct {
	cfg registerScanConfig

	mu          sync.Mutex
	states      []addrState
	values      []uint16
	stamps      []int64
	errs        []scanError
	terminal    int
	requests    int
	aborted     bool
	unsupported bool
	cancelled   bool
	done        bool
	version     uint64
	started     time.Time
}

func newRegisterScan(cfg registerScanConfig) (*registerScan, error) {
	if err := cfg.normalize(); err != nil {
		return nil, err
	}
	s := &registerScan{
		cfg:     cfg,
		states:  make([]addrState, cfg.Limit),
		values:  make([]uint16, cfg.Limit),
		stamps:  make([]int64, cfg.Limit),
		errs:    make([]scanError, cfg.Limit),
		started: time.Now(),
	}
	return s, nil
}

type scanSnapshot struct {
	States      []addrState
	Values      []uint16
	Stamps      []int64
	Errs        []scanError
	Limit       int
	FC          byte
	Unit        byte
	Terminal    int
	Requests    int
	Done        bool
	Aborted     bool
	Unsupported bool
	Cancelled   bool
	Version     uint64
}

func (s *registerScan) snapshot() scanSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := scanSnapshot{
		States:      append([]addrState(nil), s.states...),
		Values:      append([]uint16(nil), s.values...),
		Stamps:      append([]int64(nil), s.stamps...),
		Errs:        append([]scanError(nil), s.errs...),
		Limit:       s.cfg.Limit,
		FC:          s.cfg.FC,
		Unit:        s.cfg.Unit,
		Terminal:    s.terminal,
		Requests:    s.requests,
		Done:        s.done,
		Aborted:     s.aborted,
		Unsupported: s.unsupported,
		Cancelled:   s.cancelled,
		Version:     s.version,
	}
	return snap
}

func initialBlocks(limit, size int) []scanBlock {
	if limit <= 0 || size <= 0 {
		return nil
	}
	blocks := make([]scanBlock, 0, (limit+size-1)/size)
	for off := 0; off < limit; off += size {
		n := size
		if off+n > limit {
			n = limit - off
		}
		blocks = append(blocks, scanBlock{offset: off, count: n})
	}
	return blocks
}

// interleaveBlocks permutes blocks with a stride that is coprime with the block
// count. Coverage stays complete and duplicate-free while the scan order is
// non-sequential.
func interleaveBlocks(blocks []scanBlock) []scanBlock {
	n := len(blocks)
	if n <= 2 {
		return append([]scanBlock(nil), blocks...)
	}
	stride := n/2 + 1
	for gcd(stride, n) != 1 {
		stride++
		if stride >= n {
			stride = 1
		}
	}
	out := make([]scanBlock, n)
	for i := 0; i < n; i++ {
		out[i] = blocks[(i*stride)%n]
	}
	return out
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func (s *registerScan) addRequest() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	if s.cfg.Budget > 0 && s.requests > s.cfg.Budget {
		s.aborted = true
		return false
	}
	return true
}

func (s *registerScan) markInProgress(offset, count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markLocked(offset, count, stateInProgress, nil, scanErrNone, 0)
}

func (s *registerScan) markValid(block scanBlock, out readOutcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := make([]uint16, block.count)
	if len(out.Values) == block.count {
		copy(values, out.Values)
	} else if len(out.Bits) == block.count {
		for i, bit := range out.Bits {
			if bit {
				values[i] = 1
			}
		}
	} else {
		s.markLocked(block.offset, block.count, stateError, nil, scanErrProtocol, time.Now().Unix())
		return
	}
	s.markLocked(block.offset, block.count, stateValid, values, scanErrNone, time.Now().Unix())
}

func (s *registerScan) markTerminal(block scanBlock, state addrState, code scanError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markLocked(block.offset, block.count, state, nil, code, time.Now().Unix())
}

func (s *registerScan) markLocked(offset, count int, state addrState, values []uint16, code scanError, stamp int64) {
	if offset < 0 || count < 0 || offset+count > len(s.states) {
		return
	}
	for i := 0; i < count; i++ {
		idx := offset + i
		prev := s.states[idx]
		if prev.terminal() && state == stateInProgress {
			continue
		}
		s.states[idx] = state
		if !prev.terminal() && state.terminal() {
			s.terminal++
		}
		if state == stateValid && i < len(values) {
			s.values[idx] = values[i]
		} else if state != stateValid {
			s.values[idx] = 0
		}
		if stamp != 0 {
			s.stamps[idx] = stamp
		}
		s.errs[idx] = code
	}
	s.version++
}

func (s *registerScan) markRemaining(state addrState, code scanError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	for i := range s.states {
		if s.states[i].terminal() {
			continue
		}
		s.states[i] = state
		s.terminal++
		s.values[i] = 0
		s.errs[i] = code
		s.stamps[i] = now
	}
	s.version++
}

func (s *registerScan) run(ctx context.Context) {
	cfg := s.cfg
	queue := interleaveBlocks(initialBlocks(cfg.Limit, cfg.BlockSize))
	head := 0
	jobs := make(chan scanBlock)
	results := make(chan blockResult, cfg.Workers*2)
	var wg sync.WaitGroup

	for i := 0; i < cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.worker(ctx, jobs, results)
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	outstanding := 0
	stopped := false
	reason := ""
	for {
		for !stopped && outstanding < cfg.Workers && head < len(queue) {
			if ctx.Err() != nil {
				stopped = true
				reason = "cancel"
				break
			}
			if s.isAborted() {
				stopped = true
				reason = "budget"
				break
			}
			block := queue[head]
			head++
			if head > 1024 && head*2 > len(queue) {
				queue = append([]scanBlock(nil), queue[head:]...)
				head = 0
			}
			s.markInProgress(block.offset, block.count)
			select {
			case jobs <- block:
				outstanding++
			case <-ctx.Done():
				stopped = true
				reason = "cancel"
			}
		}
		if outstanding == 0 {
			if stopped || head >= len(queue) {
				break
			}
			continue
		}
		ctxDone := ctx.Done()
		if stopped {
			ctxDone = nil
		}
		select {
		case res, ok := <-results:
			if !ok {
				outstanding = 0
				continue
			}
			outstanding--
			if !stopped {
				if s.handleResult(res, &queue) {
					stopped = true
					reason = "unsupported"
				} else if s.isAborted() {
					stopped = true
					reason = "budget"
				}
			}
		case <-ctxDone:
			stopped = true
			reason = "cancel"
		}
	}

	close(jobs)
	for range results {
	}

	switch reason {
	case "unsupported":
		s.markRemaining(stateUnsupported, scanErrUnsupported)
	case "budget":
		s.markRemaining(stateError, scanErrBudget)
	case "cancel":
		s.mu.Lock()
		s.cancelled = true
		s.mu.Unlock()
		s.markInProgressCancelled()
	default:
		s.markRemaining(stateError, scanErrProtocol)
	}

	s.mu.Lock()
	s.done = true
	s.mu.Unlock()
}

func (s *registerScan) isAborted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aborted
}

func (s *registerScan) markInProgressCancelled() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	for i, st := range s.states {
		if st == stateInProgress {
			s.states[i] = stateError
			s.terminal++
			s.errs[i] = scanErrCancelled
			s.stamps[i] = now
		}
	}
	s.version++
}

func (s *registerScan) worker(ctx context.Context, jobs <-chan scanBlock, results chan<- blockResult) {
	client := newModbusClient(s.cfg.IP, s.cfg.Port, s.cfg.Timeout)
	defer client.close()
	for block := range jobs {
		res := s.processBlock(ctx, client, block)
		results <- res
		if ctx.Err() != nil {
			return
		}
	}
}

// processBlock returns exactly one result for every dispatched block. The
// dispatcher counts outstanding blocks, so a worker must never drop one on
// cancellation.
func (s *registerScan) processBlock(ctx context.Context, client *modbusClient, block scanBlock) blockResult {
	cancelled := blockResult{block: block, out: readOutcome{Kind: outcomeCancelled, Err: ctx.Err()}}
	if ctx.Err() != nil {
		return cancelled
	}
	if !s.addRequest() {
		return blockResult{block: block, out: readOutcome{Kind: outcomeError, Err: errBudgetExhausted}}
	}
	if s.cfg.Pacing > 0 {
		select {
		case <-time.After(s.cfg.Pacing):
		case <-ctx.Done():
			return cancelled
		}
	}
	out := client.read(ctx, s.cfg.Unit, s.cfg.FC, block.offset, block.count)
	if retryable(out.Kind) && block.attempt < s.cfg.MaxRetries {
		backoff := s.cfg.RetryBase << uint(block.attempt)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return cancelled
		}
	}
	return blockResult{block: block, out: out}
}

var errBudgetExhausted = errors.New("request budget exhausted")

func retryable(k outcomeKind) bool {
	switch k {
	case outcomeTimeout, outcomeBusy, outcomeGateway, outcomeMalformed,
		outcomeMismatch, outcomeDisconnected, outcomeRefused, outcomeError:
		return true
	default:
		return false
	}
}

// handleResult applies one block result. It returns true when the scan must
// stop because the selected function code is unsupported.
func (s *registerScan) handleResult(res blockResult, queue *[]scanBlock) bool {
	block := res.block
	out := res.out
	switch out.Kind {
	case outcomeOK:
		s.markValid(block, out)
		return false
	case outcomeException:
		if out.Exception == exceptionIllegalAddress {
			if block.count == 1 {
				s.markTerminal(block, stateIllegal, scanErrNone)
				return false
			}
			mid := block.count / 2
			*queue = append(*queue,
				scanBlock{offset: block.offset, count: mid},
				scanBlock{offset: block.offset + mid, count: block.count - mid},
			)
			return false
		}
		s.markTerminal(block, stateError, scanErrProtocol)
		return false
	case outcomeUnsupported:
		s.markTerminal(block, stateUnsupported, scanErrUnsupported)
		s.mu.Lock()
		s.unsupported = true
		s.mu.Unlock()
		return true
	case outcomeBusy:
		return s.retryOrMark(block, queue, stateError, scanErrBusy)
	case outcomeGateway:
		return s.retryOrMark(block, queue, stateError, scanErrGateway)
	case outcomeTimeout:
		return s.retryOrMark(block, queue, stateTimeout, scanErrTimeout)
	case outcomeMalformed:
		return s.retryOrMark(block, queue, stateError, scanErrMalformed)
	case outcomeMismatch:
		return s.retryOrMark(block, queue, stateError, scanErrMismatch)
	case outcomeRefused:
		return s.retryOrMark(block, queue, stateError, scanErrRefused)
	case outcomeDisconnected:
		return s.retryOrMark(block, queue, stateError, scanErrDisconnected)
	case outcomeCancelled:
		s.markTerminal(block, stateError, scanErrCancelled)
		return false
	default:
		code := scanErrProtocol
		if errors.Is(out.Err, errBudgetExhausted) {
			code = scanErrBudget
		}
		return s.retryOrMark(block, queue, stateError, code)
	}
}

func (s *registerScan) retryOrMark(block scanBlock, queue *[]scanBlock, state addrState, code scanError) bool {
	if block.attempt < s.cfg.MaxRetries && !s.isAborted() {
		block.attempt++
		*queue = append(*queue, block)
		return false
	}
	s.markTerminal(block, state, code)
	return false
}

// scanTest performs one logical read after validating the function-code limit
// and the 65535 boundary.
func scanTest(ctx context.Context, ip string, port int, unit, fc byte, offset, count int, timeout time.Duration) readOutcome {
	if err := validateReadRequest(fc, offset, count); err != nil {
		return readOutcome{Kind: outcomeError, Unit: unit, FC: fc, Offset: offset, Count: count, Err: err}
	}
	return readOnce(ctx, ip, port, unit, fc, offset, count, timeout)
}

func (s scanSnapshot) Progress() float64 {
	if s.Limit <= 0 {
		return 0
	}
	return float64(s.Terminal) / float64(s.Limit)
}

func (s scanSnapshot) StateAt(offset int) addrState {
	if offset < 0 || offset >= len(s.States) {
		return stateUnscanned
	}
	return s.States[offset]
}

func (s scanSnapshot) ValueAt(offset int) (uint16, bool) {
	if offset < 0 || offset >= len(s.Values) {
		return 0, false
	}
	return s.Values[offset], s.States[offset] == stateValid
}

func (s scanSnapshot) ErrorAt(offset int) string {
	if offset < 0 || offset >= len(s.Errs) {
		return ""
	}
	return s.Errs[offset].String()
}

func (s scanSnapshot) StampAt(offset int) int64 {
	if offset < 0 || offset >= len(s.Stamps) {
		return 0
	}
	return s.Stamps[offset]
}

func (s scanSnapshot) Summary() string {
	return fmt.Sprintf("%d/%d addresses (%0.1f%%), %d requests", s.Terminal, s.Limit, s.Progress()*100, s.Requests)
}
