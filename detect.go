package pythonstart

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/paketo-buildpacks/packit/v2"
	"github.com/paketo-buildpacks/packit/v2/fs"
)

// BuildPlanMetadata is the buildpack specific data included in build plan
// requirements.
type BuildPlanMetadata struct {

	// Launch flag requests the given requirement be made available during the
	// launch phase of the buildpack lifecycle.
	Launch bool `toml:"launch"`
	Build  bool `toml:"build"`
}

type projectPlan struct {
	file               string
	requires           []packit.BuildPlanRequirement
}

// Detect will return a packit.DetectFunc that will be invoked during the
// detect phase of the buildpack lifecycle.
//
// If this buildpack detects files that indicate your app is a Python project,
// it will pass detection. It will require "cpython" OR "cpython" and
// "site-packages" OR "conda-environment" as launch-time build plan
// requirements, depending on whether it detects files indicating the use of
// different package managers.
//
// If BP_LIVE_RELOAD_ENABLED=true in the build environment, it will
// additionally require "watchexec" at launch-time
func Detect() packit.DetectFunc {
	return func(context packit.DetectContext) (packit.DetectResult, error) {
		plans := []projectPlan{
			{
				file:     "pixi.lock",
				requires: []packit.BuildPlanRequirement{NewLaunchRequirement(PixiEnv)},
			},
			{
				file:     "uv.lock",
				requires: []packit.BuildPlanRequirement{NewLaunchRequirement(UvEnv)},
			},
			{
				file:     "environment.yml",
				requires: []packit.BuildPlanRequirement{NewLaunchRequirement(CondaEnv)},
			},
			{
				file:     "package-list.txt",
				requires: []packit.BuildPlanRequirement{NewLaunchRequirement(CondaEnv)},
			},
			{
				file: "pyproject.toml",
				requires: []packit.BuildPlanRequirement{
					NewLaunchRequirement(CPython),
					NewLaunchRequirement(Poetry),
					NewLaunchRequirement(PoetryVenv),
				},
			},
			{
				file: "Pipfile.lock",
				requires: []packit.BuildPlanRequirement{
					NewLaunchRequirement(CPython),
					NewLaunchRequirement(SitePackages),
					NewLaunchRequirement(PipEnv),
				},
			},
			{
				file: "requirements.txt",
				requires: []packit.BuildPlanRequirement{
					NewLaunchRequirement(CPython),
					NewLaunchRequirement(SitePackages),
				},
			},
		}

		var (
			selectedPlan packit.BuildPlan
			matched      bool
		)

		for _, candidate := range plans {
			exists, err := fs.Exists(filepath.Join(context.WorkingDir, candidate.file))
			if err != nil {
				return packit.DetectResult{}, packit.Fail.WithMessage("failed trying to stat %s: %w", candidate.file, err)
			}
			if exists {
				selectedPlan = NewBuildPlan(candidate.requires...)
				matched = true
				break
			}
		}

		if !matched {
			pythonFiles, err := filepath.Glob(filepath.Join(context.WorkingDir, "*.py"))
			if err != nil {
				return packit.DetectResult{}, packit.Fail.WithMessage("failed trying to find *.py files: %w", err)
			}
			if len(pythonFiles) < 1 {
				return packit.DetectResult{}, packit.Fail.WithMessage("No *.py, environment.yml, pixi.lock, requirements.txt, uv.lock, Pipfile.lock, pyproject.toml, or package-list.txt found")
			}
			selectedPlan = NewBuildPlan(NewLaunchRequirement(CPython))
		}

		if err := applyOptionalRequirements(&selectedPlan); err != nil {
			return packit.DetectResult{}, err
		}

		return packit.DetectResult{
			Plan: selectedPlan,
		}, nil
	}
}

func applyOptionalRequirements(plan *packit.BuildPlan) error {
	if shouldReload, err := isEnvVarTrue(LiveReloadEnvName); err != nil {
		return err
	} else if shouldReload {
		plan.Requires = append(plan.Requires, NewLaunchRequirement(WatchExec))
	}

	if shouldUsePackageManagers, err := isEnvVarTrue(PackageManagersEnvName); err != nil {
		return err
	} else if shouldUsePackageManagers {
		plan.Requires = append(plan.Requires, NewBuildRequirement(PackageManagersPlanEntry))
	}

	if shouldLaunchWithTini, err := isEnvVarTrue(LaunchWithTiniEnvName); err != nil {
		return err
	} else if shouldLaunchWithTini {
		plan.Requires = append(plan.Requires, NewLaunchRequirement(Tini))
	}

	return nil
}

func NewBuildPlan(requires ...packit.BuildPlanRequirement) packit.BuildPlan {
	return packit.BuildPlan{
		Provides: []packit.BuildPlanProvision{},
		Requires: requires,
	}
}

func NewBuildRequirement(name string) packit.BuildPlanRequirement {
	return packit.BuildPlanRequirement{
		Name: name,
		Metadata: BuildPlanMetadata{
			Build: true,
		},
	}
}

func NewLaunchRequirement(name string) packit.BuildPlanRequirement {
	return packit.BuildPlanRequirement{
		Name: name,
		Metadata: BuildPlanMetadata{
			Launch: true,
		},
	}
}

func isEnvVarTrue(varName string) (bool, error) {
	if value, found := os.LookupEnv(varName); found {
		enable, err := strconv.ParseBool(value)
		if err != nil {
			return false, fmt.Errorf("failed to parse %s value %s: %w", varName, value, err)
		}
		return enable, nil
	}
	return false, nil
}
