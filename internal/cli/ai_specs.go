package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/hpcsc/emod/internal/ai/suggest"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/oracle"
)

func RunAISpecs(ctx context.Context, path string, slices []string, attempts int, loadConfig func() (config.Config, error), connect func(context.Context, config.Config) (llm.Model, error)) error {
	cfg, err := loadConfig()
	if errors.Is(err, config.ErrNotConfigured) {
		fmt.Println(aiSetup)
		return nil
	}
	if err != nil {
		return err
	}

	source, err := readSourceFile("ai specs", path)
	if err != nil {
		return err
	}
	if _, diagnostics := oracle.Parse(source, path); len(diagnostics) > 0 {
		return formatText(diagnostics)
	}
	if attempts < 1 {
		return &LintError{Message: fmt.Sprintf("--attempts must be at least 1, got %d", attempts), ExitCode: 1}
	}

	if notice := cfg.TestedTierNotice(); notice != "" {
		fmt.Println(notice)
	}

	model, err := connect(ctx, cfg)
	if err != nil {
		return err
	}

	result, err := suggest.Specs(ctx, model, cfg.Effort, suggest.Request{
		Source:              source,
		Filename:            path,
		Slices:              slices,
		MaxAttemptsPerSlice: attempts,
	}, suggest.WithProgress(printSpecsAttempt))
	if errors.Is(err, suggest.ErrUnknownSlice) {
		return err
	}

	if err == nil && len(result.Slices) == 0 {
		if len(slices) == 0 {
			fmt.Printf("No slice of %s has a gap, so emod makes no model call.\n", path)
		} else {
			fmt.Println("No slice that --slice names has a gap, so emod makes no model call.")
		}
		return nil
	}

	notConverged := printSpecsResult(result)
	if err != nil {
		return err
	}
	if notConverged > 0 {
		return &LintError{Message: notConvergedMessage(notConverged), ExitCode: 1}
	}
	return nil
}

func printSpecsResult(result suggest.Result) (notConverged int) {
	suggestions := 0
	for _, slice := range result.Slices {
		if slice.Converged {
			suggestions += len(slice.Specs)
			continue
		}
		notConverged++
		fmt.Printf("\nslice %q has no suggestion after %s. The last attempt has these diagnostics:\n", slice.Name, attemptCount(slice.Attempts))
		for _, entry := range slice.Diagnostics {
			fmt.Printf("  %s\n", entry)
		}
	}
	if result.Diff != "" {
		fmt.Printf("\n%s", result.Diff)
	}
	fmt.Printf("\n%s.\n", suggestionCount(suggestions))
	printTokens(result.Usage)

	return notConverged
}

func printSpecsAttempt(attempt suggest.Attempt) {
	if attempt.Number == 1 {
		fmt.Printf("slice %q: %s\n", attempt.Slice, gapCount(attempt.GapCount))
	}
	if attempt.UnusableReason != "" {
		fmt.Printf("  attempt %d: %s\n", attempt.Number, attempt.UnusableReason)
		return
	}

	added := "no diagnostic"
	if len(attempt.Added) > 0 {
		added = diagnosticCount(len(attempt.Added))
	}
	fmt.Printf("  attempt %d: closes %s, adds %s\n", attempt.Number, gapCount(attempt.Closed), added)
}

func gapCount(count int) string {
	if count == 1 {
		return "1 gap"
	}
	return fmt.Sprintf("%d gaps", count)
}

func attemptCount(count int) string {
	if count == 1 {
		return "1 attempt"
	}
	return fmt.Sprintf("%d attempts", count)
}

func suggestionCount(count int) string {
	if count == 1 {
		return "1 suggestion"
	}
	return fmt.Sprintf("%d suggestions", count)
}

func notConvergedMessage(count int) string {
	if count == 1 {
		return "AI did not converge for 1 slice, so emod suggests no spec for it"
	}
	return fmt.Sprintf("AI did not converge for %d slices, so emod suggests no spec for them", count)
}
