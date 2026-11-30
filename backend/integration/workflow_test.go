package integration

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dx-os-lab/dx-os/backend/internal/notifications"
	"github.com/dx-os-lab/dx-os/backend/internal/platform/auth"
	"github.com/dx-os-lab/dx-os/backend/internal/procurement"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) (exitCode int) {
	databaseURL := os.Getenv("DXOS_TEST_DATABASE_URL")
	if databaseURL == "" {
		return m.Run()
	}
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil || !strings.HasPrefix(config.ConnConfig.Database, "dxos_test_") {
		fmt.Fprintln(os.Stderr, "DXOS_TEST_DATABASE_URL must name a separate dxos_test_* database")
		return 1
	}
	testURL, err := url.Parse(databaseURL)
	if err != nil || (testURL.Scheme != "postgres" && testURL.Scheme != "postgresql") {
		fmt.Fprintln(os.Stderr, "DXOS_TEST_DATABASE_URL must be a postgres:// or postgresql:// URL")
		return 1
	}
	admin, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect integration database:", err)
		return 1
	}
	defer admin.Close()
	database := "dxos_test_" + strings.ToLower(rand.Text())
	identifier := pgx.Identifier{database}.Sanitize()
	if _, err = admin.Exec(context.Background(), "CREATE DATABASE "+identifier); err != nil {
		fmt.Fprintln(os.Stderr, "create isolated integration database:", err)
		return 1
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			fmt.Fprintln(os.Stderr, "remove isolated integration database:", err)
			exitCode = 1
		}
	}()
	testURL.Path = "/" + database
	testURL.RawPath = ""
	databaseURL = testURL.String()
	targetConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil || targetConfig.ConnConfig.Database != database {
		fmt.Fprintln(os.Stderr, "integration URL must select the newly created database")
		return 1
	}
	if err = os.Setenv("DXOS_TEST_DATABASE_URL", databaseURL); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	// Exercise the application's migration entry point and its repeat-run checksums.
	for range 2 {
		command := exec.Command("go", "run", "./cmd/migrate")
		command.Dir = ".."
		command.Env = append(os.Environ(), "DATABASE_URL="+databaseURL, "MIGRATIONS_PATH=migrations")
		if output, err := command.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "integration migration failed: %v\n%s", err, output)
			return 1
		}
	}
	return m.Run()
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DXOS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set DXOS_TEST_DATABASE_URL to an isolated dxos_test_* PostgreSQL database")
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 8
	config.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func queryID(t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(t.Context(), query, args...).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func execute(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	pool                                     *pgxpool.Pool
	store                                    *procurement.Store
	organization, department, budget         string
	employee, manager, otherManager, finance auth.Principal
	outsideDepartment, outsideOrganization   auth.Principal
}

func newFixture(t *testing.T, pool *pgxpool.Pool) fixture {
	t.Helper()
	f := fixture{pool: pool, store: procurement.NewStore(pool, nil)}
	f.organization = queryID(t, pool, `INSERT INTO organizations (code, name) VALUES ($1, 'Integration organization') RETURNING id::text`, "TEST-"+rand.Text())
	f.department = queryID(t, pool, `INSERT INTO departments (organization_id, code, name) VALUES ($1, 'GENERAL', 'Integration department') RETURNING id::text`, f.organization)
	otherDepartment := queryID(t, pool, `INSERT INTO departments (organization_id, code, name) VALUES ($1, 'OTHER', 'Other department') RETURNING id::text`, f.organization)
	otherOrganization := queryID(t, pool, `INSERT INTO organizations (code, name) VALUES ($1, 'Other organization') RETURNING id::text`, "TEST-"+rand.Text())
	foreignDepartment := queryID(t, pool, `INSERT INTO departments (organization_id, code, name) VALUES ($1, 'GENERAL', 'Other organization department') RETURNING id::text`, otherOrganization)
	addUser := func(department, role string) auth.Principal {
		principal := auth.Principal{Subject: "test-" + rand.Text(), Username: "test-" + rand.Text(), Roles: []string{role}}
		execute(t, pool, `INSERT INTO users (keycloak_subject, username, display_name, department_id) VALUES ($1, $2, $2, $3)`, principal.Subject, principal.Username, department)
		return principal
	}
	f.employee = addUser(f.department, "employee")
	f.manager = addUser(f.department, "department_manager")
	f.otherManager = addUser(f.department, "department_manager")
	f.finance = addUser(f.department, "finance")
	f.outsideDepartment = addUser(otherDepartment, "department_manager")
	f.outsideOrganization = addUser(foreignDepartment, "finance")
	period := queryID(t, pool, `INSERT INTO budget_periods (organization_id, code, name, starts_on, ends_on) VALUES ($1, 'TEST', 'Integration budget', CURRENT_DATE - 1, CURRENT_DATE + 1) RETURNING id::text`, f.organization)
	f.budget = queryID(t, pool, `INSERT INTO budget_allocations (budget_period_id, cost_center, currency, allocated_amount) VALUES ($1, 'TEST-OPS', 'VND', 100) RETURNING id::text`, period)
	return f
}

func (f fixture) request(t *testing.T, amount string) procurement.PurchaseRequest {
	t.Helper()
	request, err := f.store.Create(t.Context(), f.employee, procurement.CreateInput{
		Title: "Integration spare parts request", Reason: "Verify the procurement transaction with PostgreSQL",
		Currency: "VND", CostCenter: "TEST-OPS",
		Items: []procurement.CreateItemInput{{Description: "Test spare part", Quantity: "1", Unit: "piece", UnitPrice: amount}},
	}, "integration-create")
	if err != nil {
		t.Fatal(err)
	}
	return f.transition(t, f.employee, request, procurement.ActionSubmit)
}

func (f fixture) transition(t *testing.T, actor auth.Principal, request procurement.PurchaseRequest, action procurement.Action) procurement.PurchaseRequest {
	t.Helper()
	updated, err := f.store.Transition(t.Context(), actor, request.ID, procurement.TransitionInput{
		Action: action, ExpectedVersion: request.Version, IdempotencyKey: rand.Text(), Comment: "Integration verification",
	})
	if err != nil {
		t.Fatal(err)
	}
	return updated
}

func concurrently(run func(int) error) [2]error {
	var results [2]error
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	var finished sync.WaitGroup
	finished.Add(2)
	for i := range 2 {
		go func() {
			defer finished.Done()
			ready.Done()
			<-start
			results[i] = run(i)
		}()
	}
	ready.Wait()
	close(start)
	finished.Wait()
	return results
}

func approvalFacts(t *testing.T, f fixture, id string) string {
	t.Helper()
	return queryID(t, f.pool, `SELECT jsonb_build_object(
		'status', pr.status, 'version', pr.version,
		'events', (SELECT count(*) FROM process_events WHERE purchase_request_id=pr.id),
		'audit', (SELECT count(*) FROM audit_logs WHERE resource_id=pr.id),
		'outbox', (SELECT count(*) FROM outbox_events WHERE resource_id=pr.id),
		'reservations', (SELECT count(*) FROM budget_reservations WHERE purchase_request_id=pr.id)
	)::text FROM purchase_requests pr WHERE pr.id=$1`, id)
}

func TestPostgresProcurement(t *testing.T) {
	pool := testPool(t)
	t.Run("competing requests preserve budget and roll back the loser", func(t *testing.T) {
		f := newFixture(t, pool)
		requests := [2]procurement.PurchaseRequest{f.request(t, "80"), f.request(t, "80")}
		before := [2]string{approvalFacts(t, f, requests[0].ID), approvalFacts(t, f, requests[1].ID)}
		actors := [2]auth.Principal{f.manager, f.otherManager}
		results := concurrently(func(i int) error {
			_, err := f.store.Transition(t.Context(), actors[i], requests[i].ID, procurement.TransitionInput{
				Action: procurement.ActionApprove, ExpectedVersion: requests[i].Version, IdempotencyKey: rand.Text(),
			})
			return err
		})
		succeeded := 0
		for i, err := range results {
			if err == nil {
				succeeded++
			} else {
				if !errors.Is(err, procurement.ErrInsufficientBudget) {
					t.Fatalf("expected insufficient budget, got %v", err)
				}
				if after := approvalFacts(t, f, requests[i].ID); after != before[i] {
					t.Fatalf("failed approval changed state/history: before=%s after=%s", before[i], after)
				}
			}
		}
		if succeeded != 1 {
			t.Fatalf("expected one approval, got %d: %v", succeeded, results)
		}
		if amount := queryID(t, pool, `SELECT reserved_amount::text FROM budget_allocations WHERE id=$1`, f.budget); amount != "80.0000" {
			t.Fatalf("reserved budget = %s", amount)
		}
	})
	t.Run("one version can only be approved once", func(t *testing.T) {
		f := newFixture(t, pool)
		request := f.request(t, "40")
		actors := [2]auth.Principal{f.manager, f.otherManager}
		results := concurrently(func(i int) error {
			_, err := f.store.Transition(t.Context(), actors[i], request.ID, procurement.TransitionInput{
				Action: procurement.ActionApprove, ExpectedVersion: request.Version, IdempotencyKey: rand.Text(),
			})
			return err
		})
		if (results[0] == nil) == (results[1] == nil) {
			t.Fatalf("expected one winner and one rejected approval, got %v", results)
		}
		for _, err := range results {
			if err != nil && !errors.Is(err, procurement.ErrVersionConflict) && !errors.Is(err, procurement.ErrInvalidTransition) && !errors.Is(err, procurement.ErrForbidden) {
				t.Fatalf("unexpected approval failure: %v", err)
			}
		}
		if count := queryID(t, pool, `SELECT count(*)::text FROM process_events WHERE purchase_request_id=$1 AND event_type='MANAGER_APPROVED'`, request.ID); count != "1" {
			t.Fatalf("manager approval event count = %s", count)
		}
	})
	t.Run("concurrent replay writes one event audit and notification", func(t *testing.T) {
		f := newFixture(t, pool)
		request := f.request(t, "40")
		input := procurement.TransitionInput{Action: procurement.ActionApprove, ExpectedVersion: request.Version, IdempotencyKey: rand.Text()}
		results := concurrently(func(int) error {
			_, err := f.store.Transition(t.Context(), f.manager, request.ID, input)
			return err
		})
		if results[0] != nil || results[1] != nil {
			t.Fatalf("replay failed: %v", results)
		}
		for _, query := range []string{
			`SELECT count(*)::text FROM process_events WHERE purchase_request_id=$1 AND event_type='MANAGER_APPROVED'`,
			`SELECT count(*)::text FROM audit_logs WHERE resource_id=$1 AND action='MANAGER_APPROVED'`,
			`SELECT count(*)::text FROM outbox_events WHERE resource_id=$1 AND event_type='MANAGER_APPROVED'`,
		} {
			if count := queryID(t, pool, query, request.ID); count != "1" {
				t.Fatalf("replay wrote %s rows for %s", count, query)
			}
		}
		before := approvalFacts(t, f, request.ID)
		input.Action = procurement.ActionReject
		input.Comment = "A different action must conflict"
		if _, err := f.store.Transition(t.Context(), f.manager, request.ID, input); !errors.Is(err, procurement.ErrIdempotencyConflict) {
			t.Fatalf("changed replay intent returned %v", err)
		}
		if after := approvalFacts(t, f, request.ID); after != before {
			t.Fatal("conflicting replay changed the request")
		}
	})
	t.Run("department and organization boundaries reject access", func(t *testing.T) {
		f := newFixture(t, pool)
		request := f.request(t, "40")
		for _, actor := range []auth.Principal{f.outsideDepartment, f.outsideOrganization} {
			if _, err := f.store.Get(t.Context(), actor, request.ID); !errors.Is(err, procurement.ErrNotFound) {
				t.Fatalf("outside scope read returned %v", err)
			}
		}
		before := approvalFacts(t, f, request.ID)
		if _, err := f.store.Transition(t.Context(), f.outsideDepartment, request.ID, procurement.TransitionInput{
			Action: procurement.ActionApprove, ExpectedVersion: request.Version, IdempotencyKey: rand.Text(),
		}); !errors.Is(err, procurement.ErrNotFound) {
			t.Fatalf("outside department approval returned %v", err)
		}
		if after := approvalFacts(t, f, request.ID); after != before {
			t.Fatal("rejected outside-scope approval changed history")
		}
		request = f.transition(t, f.manager, request, procurement.ActionApprove)
		if _, err := f.store.Transition(t.Context(), f.outsideOrganization, request.ID, procurement.TransitionInput{
			Action: procurement.ActionApprove, ExpectedVersion: request.Version, IdempotencyKey: rand.Text(),
		}); !errors.Is(err, procurement.ErrNotFound) {
			t.Fatalf("outside organization finance approval returned %v", err)
		}
	})
}

func TestPostgresOutbox(t *testing.T) {
	pool := testPool(t)
	f := newFixture(t, pool)
	actorID := queryID(t, pool, `SELECT id::text FROM users WHERE keycloak_subject=$1`, f.employee.Subject)
	queue := func(resourceType string) string {
		return queryID(t, pool, `INSERT INTO outbox_events
			(event_type, resource_type, resource_id, organization_id, actor_id, recipient_role, title, body)
			VALUES ('INTEGRATION', $1, gen_random_uuid(), $2, $3, 'employee', 'Integration delivery', 'Synthetic event')
			RETURNING id::text`, resourceType, f.organization, actorID)
	}
	execute(t, pool, `CREATE FUNCTION dxos_test_reject_notification() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'simulated delivery failure' USING ERRCODE='23514'; END $$`)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, `DROP TRIGGER IF EXISTS dxos_test_reject_notification ON user_notifications; DROP FUNCTION dxos_test_reject_notification()`); err != nil {
			t.Errorf("remove test failure injection: %v", err)
		}
	})
	installFailure := func() {
		execute(t, pool, `CREATE TRIGGER dxos_test_reject_notification BEFORE INSERT ON user_notifications
			FOR EACH ROW WHEN (NEW.resource_type='integration_fault') EXECUTE FUNCTION dxos_test_reject_notification()`)
	}
	installFailure()
	worker := notifications.NewWorker(pool)
	bad, good := queue("integration_fault"), queue("integration_good")
	t.Run("bad event defers while healthy events commit", func(t *testing.T) {
		if _, err := worker.ProcessBatch(t.Context(), 200); err == nil {
			t.Fatal("expected a saved delivery failure")
		}
		if state := queryID(t, pool, `SELECT status || ':' || attempts::text || ':' || (last_error IS NOT NULL)::text || ':' || (next_attempt_at > now())::text FROM outbox_events WHERE id=$1`, bad); state != "PENDING:1:true:true" {
			t.Fatalf("retry state = %s", state)
		}
		if count := queryID(t, pool, `SELECT count(*)::text FROM user_notifications WHERE outbox_event_id=$1`, good); count != "1" {
			t.Fatalf("healthy notification count = %s", count)
		}
		if _, err := worker.ProcessBatch(t.Context(), 200); err != nil {
			t.Fatal(err)
		}
		if attempts := queryID(t, pool, `SELECT attempts::text FROM outbox_events WHERE id=$1`, bad); attempts != "1" {
			t.Fatalf("backoff was ignored: attempts=%s", attempts)
		}
	})
	t.Run("recovery delivers once and clears the error", func(t *testing.T) {
		execute(t, pool, `DROP TRIGGER dxos_test_reject_notification ON user_notifications`)
		execute(t, pool, `UPDATE outbox_events SET next_attempt_at=now() - interval '1 second' WHERE id=$1`, bad)
		if _, err := worker.ProcessBatch(t.Context(), 200); err != nil {
			t.Fatal(err)
		}
		if state := queryID(t, pool, `SELECT status || ':' || attempts::text || ':' || (last_error IS NULL)::text FROM outbox_events WHERE id=$1`, bad); state != "PROCESSED:2:true" {
			t.Fatalf("recovered state = %s", state)
		}
		execute(t, pool, `UPDATE outbox_events SET status='PENDING', next_attempt_at=now(), processed_at=NULL WHERE id=$1`, bad)
		if _, err := worker.ProcessBatch(t.Context(), 200); err != nil {
			t.Fatal(err)
		}
		if count := queryID(t, pool, `SELECT count(*)::text FROM user_notifications WHERE outbox_event_id=$1`, bad); count != "1" {
			t.Fatalf("replayed delivery count = %s", count)
		}
	})
	t.Run("five failed attempts move the event to dead", func(t *testing.T) {
		installFailure()
		id := queue("integration_fault")
		for attempt := 1; attempt <= 5; attempt++ {
			execute(t, pool, `UPDATE outbox_events SET next_attempt_at=now() - interval '1 second' WHERE id=$1`, id)
			if _, err := worker.ProcessBatch(t.Context(), 200); err == nil {
				t.Fatalf("attempt %d unexpectedly succeeded", attempt)
			}
		}
		if state := queryID(t, pool, `SELECT status || ':' || attempts::text FROM outbox_events WHERE id=$1`, id); state != "DEAD:5" {
			t.Fatalf("exhausted retry state = %s", state)
		}
		if _, err := worker.ProcessBatch(t.Context(), 200); err != nil {
			t.Fatalf("dead event was processed again: %v", err)
		}
	})
	t.Run("two workers create one notification per event", func(t *testing.T) {
		ids := make([]string, 20)
		for i := range ids {
			ids[i] = queue("integration_good")
		}
		results := concurrently(func(int) error {
			_, err := notifications.NewWorker(pool).ProcessBatch(context.Background(), 200)
			return err
		})
		if results[0] != nil || results[1] != nil {
			t.Fatalf("concurrent workers failed: %v", results)
		}
		if count := queryID(t, pool, `SELECT count(*)::text FROM user_notifications WHERE outbox_event_id=ANY($1::uuid[])`, ids); count != "20" {
			t.Fatalf("expected 20 unique notifications, got %s", count)
		}
	})
}
