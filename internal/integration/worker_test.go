package integration

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/repository"
	"go.uber.org/zap"
)

const testTimeout = 5 * time.Second

var errStore = errors.New("store error")

type statusUpdate struct {
	Number  string
	Status  string
	Accrual float64
}

type stubStore struct {
	repository.Storage

	mu         sync.Mutex
	updateErr  error
	updates    []statusUpdate
	calls      int
	processing func(call int) ([]string, error)
}

func (s *stubStore) UpdateOrderStatus(_ context.Context, number, status string, accrual float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updates = append(s.updates, statusUpdate{Number: number, Status: status, Accrual: accrual})
	return s.updateErr
}

func (s *stubStore) GetProcessingNumbers(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.processing(s.calls)
}

func (s *stubStore) gotUpdates() []statusUpdate {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updates
}

func (s *stubStore) gotCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

type accrualReply struct {
	status     int
	body       string
	retryAfter string
}

type fakeAccrual struct {
	mu        sync.Mutex
	replies   map[string]accrualReply
	requests  []string
	onRequest func()
}

func (f *fakeAccrual) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	number := strings.TrimPrefix(r.URL.Path, "/api/orders/")

	f.mu.Lock()
	f.requests = append(f.requests, number)
	reply, ok := f.replies[number]
	onRequest := f.onRequest
	f.mu.Unlock()

	if onRequest != nil {
		onRequest()
	}
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if reply.retryAfter != "" {
		w.Header().Set("Retry-After", reply.retryAfter)
	}
	if reply.body != "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(reply.status)
	io.WriteString(w, reply.body)
}

func (f *fakeAccrual) gotRequests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests
}

func newTestWorker(t *testing.T, accrual *fakeAccrual) *Worker {
	t.Helper()
	srv := httptest.NewServer(accrual)
	t.Cleanup(srv.Close)
	return NewWorker(NewClient(), srv.URL)
}

func TestGetAccrualResponse(t *testing.T) {
	const number = "79927398713"

	tests := []struct {
		name      string
		reply     accrualReply
		want      *models.AccrualResponse
		wantRetry time.Duration
		wantErr   bool
	}{
		{
			name:  "200 with accrual",
			reply: accrualReply{status: http.StatusOK, body: `{"order":"79927398713","status":"PROCESSED","accrual":500.5}`},
			want:  &models.AccrualResponse{Order: number, Status: "PROCESSED", Accrual: 500.5},
		},
		{
			name:  "204 order is not registered",
			reply: accrualReply{status: http.StatusNoContent},
		},
		{
			name:      "429 with Retry-After",
			reply:     accrualReply{status: http.StatusTooManyRequests, retryAfter: "2"},
			wantRetry: 2 * time.Second,
		},
		{
			name:      "429 without Retry-After falls back to default",
			reply:     accrualReply{status: http.StatusTooManyRequests},
			wantRetry: 30 * time.Second,
		},
		{
			name:    "500",
			reply:   accrualReply{status: http.StatusInternalServerError},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accrual := &fakeAccrual{replies: map[string]accrualReply{number: tt.reply}}
			worker := newTestWorker(t, accrual)

			got, err := worker.getAccrualResponse(context.Background(), number)

			var rateLimit *RateLimitError
			switch {
			case tt.wantRetry > 0:
				if !errors.As(err, &rateLimit) {
					t.Fatalf("err = %v, want RateLimitError", err)
				}
				if rateLimit.RetryAfter != tt.wantRetry {
					t.Errorf("RetryAfter = %v, want %v", rateLimit.RetryAfter, tt.wantRetry)
				}
			case tt.wantErr:
				if err == nil {
					t.Fatal("err = nil, want error")
				}
				if errors.As(err, &rateLimit) {
					t.Errorf("err = %v, want non rate limit error", err)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("response = %+v, want %+v", got, tt.want)
			}
			if requests := accrual.gotRequests(); !reflect.DeepEqual(requests, []string{number}) {
				t.Errorf("accrual got requests %q, want %q", requests, []string{number})
			}
		})
	}
}

func TestGetAccrualResponse_ServerUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	worker := NewWorker(NewClient(), url)
	got, err := worker.getAccrualResponse(context.Background(), "79927398713")
	if err == nil {
		t.Fatal("err = nil, want connection error")
	}
	if got != nil {
		t.Errorf("response = %+v, want nil", got)
	}
}

func TestRunWorker(t *testing.T) {
	processed := func(number, accrual string) accrualReply {
		return accrualReply{status: http.StatusOK, body: `{"order":"` + number + `","status":"PROCESSED","accrual":` + accrual + `}`}
	}

	tests := []struct {
		name         string
		jobs         [][]string
		replies      map[string]accrualReply
		updateErr    error
		wantRequests []string
		wantUpdates  []statusUpdate
	}{
		{
			name:         "processed order is saved with accrual",
			jobs:         [][]string{{"1"}},
			replies:      map[string]accrualReply{"1": processed("1", "500.5")},
			wantRequests: []string{"1"},
			wantUpdates:  []statusUpdate{{Number: "1", Status: "PROCESSED", Accrual: 500.5}},
		},
		{
			name:         "registered order is saved as NEW",
			jobs:         [][]string{{"1"}},
			replies:      map[string]accrualReply{"1": {status: http.StatusOK, body: `{"order":"1","status":"REGISTERED"}`}},
			wantRequests: []string{"1"},
			wantUpdates:  []statusUpdate{{Number: "1", Status: "NEW"}},
		},
		{
			name:         "order unknown to accrual is left untouched",
			jobs:         [][]string{{"1"}},
			replies:      map[string]accrualReply{},
			wantRequests: []string{"1"},
		},
		{
			name: "accrual failure on one order does not stop the batch",
			jobs: [][]string{{"1", "2"}},
			replies: map[string]accrualReply{
				"1": {status: http.StatusInternalServerError},
				"2": processed("2", "10"),
			},
			wantRequests: []string{"1", "2"},
			wantUpdates:  []statusUpdate{{Number: "2", Status: "PROCESSED", Accrual: 10}},
		},
		{
			name: "store failure on one order does not stop the batch",
			jobs: [][]string{{"1", "2"}},
			replies: map[string]accrualReply{
				"1": processed("1", "10"),
				"2": processed("2", "20"),
			},
			updateErr:    errStore,
			wantRequests: []string{"1", "2"},
			wantUpdates: []statusUpdate{
				{Number: "1", Status: "PROCESSED", Accrual: 10},
				{Number: "2", Status: "PROCESSED", Accrual: 20},
			},
		},
		{
			name: "empty batch makes no requests",
			jobs: [][]string{{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accrual := &fakeAccrual{replies: tt.replies}
			worker := newTestWorker(t, accrual)
			store := &stubStore{updateErr: tt.updateErr}

			jobs := make(chan []string, len(tt.jobs))
			for _, job := range tt.jobs {
				jobs <- job
			}
			close(jobs)

			worker.RunWorker(context.Background(), store, zap.NewNop().Sugar(), jobs)

			if got := accrual.gotRequests(); !reflect.DeepEqual(got, tt.wantRequests) {
				t.Errorf("accrual got requests %q, want %q", got, tt.wantRequests)
			}
			if got := store.gotUpdates(); !reflect.DeepEqual(got, tt.wantUpdates) {
				t.Errorf("store got updates %+v, want %+v", got, tt.wantUpdates)
			}
		})
	}
}

func TestRunWorker_RateLimitPausesAndSkipsRestOfBatch(t *testing.T) {
	accrual := &fakeAccrual{replies: map[string]accrualReply{
		"1": {status: http.StatusTooManyRequests, retryAfter: "1"},
		"2": {status: http.StatusOK, body: `{"order":"2","status":"PROCESSED","accrual":20}`},
		"3": {status: http.StatusOK, body: `{"order":"3","status":"PROCESSED","accrual":30}`},
	}}
	worker := newTestWorker(t, accrual)
	store := &stubStore{}

	jobs := make(chan []string, 2)
	jobs <- []string{"1", "2"}
	jobs <- []string{"3"}
	close(jobs)

	start := time.Now()
	worker.RunWorker(context.Background(), store, zap.NewNop().Sugar(), jobs)
	elapsed := time.Since(start)

	if elapsed < time.Second {
		t.Errorf("worker finished in %v, want at least 1s pause after 429", elapsed)
	}
	if got, want := accrual.gotRequests(), []string{"1", "3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("accrual got requests %q, want %q", got, want)
	}
	want := []statusUpdate{{Number: "3", Status: "PROCESSED", Accrual: 30}}
	if got := store.gotUpdates(); !reflect.DeepEqual(got, want) {
		t.Errorf("store got updates %+v, want %+v", got, want)
	}
}

func TestRunWorker_StopsOnContextCancelDuringRateLimitPause(t *testing.T) {
	hit := make(chan struct{}, 1)
	accrual := &fakeAccrual{
		replies: map[string]accrualReply{
			"1": {status: http.StatusTooManyRequests, retryAfter: "60"},
		},
		onRequest: func() {
			select {
			case hit <- struct{}{}:
			default:
			}
		},
	}
	worker := newTestWorker(t, accrual)
	store := &stubStore{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	jobs := make(chan []string, 1)
	jobs <- []string{"1", "2"}

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.RunWorker(ctx, store, zap.NewNop().Sugar(), jobs)
	}()

	select {
	case <-hit:
	case <-time.After(testTimeout):
		t.Fatal("accrual was not requested")
	}
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(testTimeout):
		t.Fatal("worker did not stop after context cancel")
	}

	if got, want := accrual.gotRequests(), []string{"1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("accrual got requests %q, want %q", got, want)
	}
	if got := store.gotUpdates(); len(got) != 0 {
		t.Errorf("store got updates %+v, want none", got)
	}
}

func startCollector(t *testing.T, store *stubStore) (<-chan []string, context.CancelFunc) {
	t.Helper()
	worker := NewWorker(NewClient(), "")
	worker.interval = 5 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	jobs := make(chan []string)
	go worker.RunCollector(ctx, store, zap.NewNop().Sugar(), jobs)
	return jobs, cancel
}

func receiveJob(t *testing.T, jobs <-chan []string) []string {
	t.Helper()
	select {
	case job, ok := <-jobs:
		if !ok {
			t.Fatal("jobs channel closed before delivering a job")
		}
		return job
	case <-time.After(testTimeout):
		t.Fatal("timed out waiting for a job")
	}
	return nil
}

func waitClosed(t *testing.T, jobs <-chan []string) {
	t.Helper()
	deadline := time.After(testTimeout)
	for {
		select {
		case _, ok := <-jobs:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("jobs channel was not closed after context cancel")
		}
	}
}

func TestRunCollector_DeliversProcessingOrders(t *testing.T) {
	want := []string{"1", "2"}
	store := &stubStore{processing: func(int) ([]string, error) { return want, nil }}

	jobs, cancel := startCollector(t, store)

	if got := receiveJob(t, jobs); !reflect.DeepEqual(got, want) {
		t.Errorf("job = %q, want %q", got, want)
	}

	cancel()
	waitClosed(t, jobs)
}

func TestRunCollector_KeepsPollingAfterStoreError(t *testing.T) {
	want := []string{"1"}
	store := &stubStore{processing: func(call int) ([]string, error) {
		if call == 1 {
			return nil, errStore
		}
		return want, nil
	}}

	jobs, cancel := startCollector(t, store)

	if got := receiveJob(t, jobs); !reflect.DeepEqual(got, want) {
		t.Errorf("job = %q, want %q", got, want)
	}
	if calls := store.gotCalls(); calls < 2 {
		t.Errorf("store polled %d times, want at least 2", calls)
	}

	cancel()
	waitClosed(t, jobs)
}
