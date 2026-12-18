package notification

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"notification-srv/pb/notificationpb"
)

func TestBrokerTenantIsolationAndConcurrency(t *testing.T) {
	b := NewBroker()
	tenantA := uuid.NewString()
	tenantB := uuid.NewString()

	chA := b.Subscribe(tenantA)
	chB := b.Subscribe(tenantB)
	defer b.Unsubscribe(tenantA, chA)
	defer b.Unsubscribe(tenantB, chB)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.Publish(Event{EventType: "QUEUE_CREATED", TenantID: tenantA, Message: "ok"})
		}()
	}
	wg.Wait()

	// Tenant A receives 10 events; Tenant B receives 0
	for i := 0; i < 10; i++ {
		select {
		case ev := <-chA:
			assert.Equal(t, tenantA, ev.TenantID)
		case <-time.After(time.Second):
			t.Fatal("timeout waiting for tenantA event")
		}
	}

	select {
	case ev := <-chB:
		t.Fatalf("tenantB should not receive tenantA event: %+v", ev)
	default:
	}
}

func TestGRPCServerPublishEvent(t *testing.T) {
	b := NewBroker()
	tenantA := uuid.NewString()
	ch := b.Subscribe(tenantA)
	defer b.Unsubscribe(tenantA, ch)

	srv := NewGRPCServer(b)
	ctx := context.WithValue(context.Background(), metaCtxKey{}, grpcMeta{tenantID: tenantA, corrID: "corr-1"})

	resp, err := srv.PublishEvent(ctx, &notificationpb.PublishEventRequest{
		EventType: "QUEUE_CREATED",
		QueueCode: "A-001",
		Message:   "Antrean baru A-001",
	})
	require.NoError(t, err)
	assert.True(t, resp.GetDelivered())

	ev := <-ch
	assert.Equal(t, "A-001", ev.QueueCode)

	// Invalid tenant metadata -> InvalidArgument
	_, err = srv.PublishEvent(context.Background(), &notificationpb.PublishEventRequest{EventType: "X"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
