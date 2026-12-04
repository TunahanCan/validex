package e2e

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cucumber/godog"
)

func TestFeatures(t *testing.T) {
	harness := newTestHarness(t)
	defer func() {
		if err := harness.close(); err != nil {
			t.Errorf("close Cucumber browser harness: %v", err)
		}
	}()
	world := newBrowserWorld(harness)
	var executedScenarios atomic.Uint64

	tags := strings.TrimSpace(os.Getenv("VALIDEX_E2E_TAGS"))

	suite := godog.TestSuite{
		Name: "validex-browser-acceptance",
		ScenarioInitializer: func(scenarioContext *godog.ScenarioContext) {
			scenarioContext.Before(func(ctx context.Context, scenario *godog.Scenario) (context.Context, error) {
				executedScenarios.Add(1)
				return world.beforeScenario(ctx, scenario)
			})
			scenarioContext.After(world.afterScenario)
			registerCommonSteps(scenarioContext, world)
			registerSmokeSteps(scenarioContext, world)
			registerShellSteps(scenarioContext, world)
			registerRequestSteps(scenarioContext, world)
			registerRequestContractCancellationSteps(scenarioContext, world)
			registerRequestActionSteps(scenarioContext, world)
			registerCollectionSteps(scenarioContext, world)
			registerMockSteps(scenarioContext, world)
			registerJSONSteps(scenarioContext, world)
			registerDiagnosticsSteps(scenarioContext, world)
			registerPerformanceWorkbenchSteps(scenarioContext, world)
			registerProtocolAutomationSteps(scenarioContext, world)
			registerResponsiveSteps(scenarioContext, world)
			registerStorageResilienceSteps(scenarioContext, world)
			registerAuxiliaryActionSteps(scenarioContext, world)
			registerSecondaryUISteps(scenarioContext, world)
		},
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"features"},
			Strict:   true,
			Tags:     tags,
			TestingT: t,
		},
	}
	if status := suite.Run(); status != 0 {
		t.Fatalf("Cucumber browser suite failed with status %d", status)
	}
	if executedScenarios.Load() == 0 {
		t.Fatalf("Cucumber browser suite matched no scenarios (VALIDEX_E2E_TAGS=%q)", tags)
	}
}
