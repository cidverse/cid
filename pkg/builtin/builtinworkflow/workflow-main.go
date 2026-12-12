package builtinworkflow

import (
	"github.com/cidverse/cid/pkg/builtin/builtinaction/ansible/ansibledeploy"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/ansible/ansiblelint"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/betterleaks/betterleaksscan"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/cargo/cargobuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/cargo/cargotest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/changelog/changeloggenerate"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/checksum/checksumartifacts"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/dotnet/dotnetbuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/dotnet/dotnettest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/github/githubpagespublish"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/github/githubreleasepublish"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gitlab/gitlabpagespublish"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gitlab/gitlabreleasepublish"
	// "github.com/cidverse/cid/pkg/builtin/builtinaction/gitleaks/gitleaksscan" // replaced by betterleaks
	"github.com/cidverse/cid/pkg/builtin/builtinaction/golang/gobuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/golang/golangcilint"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/golang/gotest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradlebuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradlepublish"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradletest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helm/helmbuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helm/helmdeploy"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helm/helmlint"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helm/helmpublishnexus"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helm/helmpublishregistry"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helmfile/helmfiledeploy"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/helmfile/helmfilelint"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/hugo/hugobuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/maven/mavenbuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/maven/mavenpublish"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/maven/maventest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/npm/npmbuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/npm/npmlint"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/npm/npmtest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/poetry/poetrybuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/poetry/poetrytest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/rspress/rspressbuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sbom/sbommerge"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/semgrep/semgrepscan"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sign/mavenbundlesign"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sign/signartifacts"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sign/sigstoresign"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sonarqube/sonarqubescan"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/syft/syftsbom"
	// "github.com/cidverse/cid/pkg/builtin/builtinaction/trivy/trivyfsscan"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/uv/uvbuild"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/uv/uvtest"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/virustotal/virustotalscan"
	"github.com/cidverse/cid/pkg/constants"
	"github.com/cidverse/cid/pkg/core/catalog"
)

// releaseBinariesExpression selects release workflows of projects with an application module of a binary producing build
// system (go-build / cargo-build, gradle-build / maven-build for executable jars), used for the checksum action.
var releaseBinariesExpression = `CID_WORKFLOW_TYPE == "release" && ` + common.ProjectBuildSystemRoleExpression([]string{"gomod", "cargo", "gradle", "maven"}, common.BinaryRoles)

// releaseSignExpression selects release workflows of projects with an application or library module of a syft-sbom build system
// (binaries or SBOMs), used for the signing actions so no SBOM is released unsigned.
var releaseSignExpression = `CID_WORKFLOW_TYPE == "release" && ` + common.ProjectBuildSystemRoleExpression(syftsbom.BuildSystems, common.SBOMRoles)

func GetWorkflows() []catalog.Workflow {
	var workflows []catalog.Workflow

	// main workflow
	workflows = append(workflows, catalog.Workflow{
		Repository:  "builtin",
		Name:        "main",
		Description: `The main workflow is the default workflow if no workflow name is provided.`,
		Version:     constants.Version,
		Rules:       []catalog.WorkflowRule{},
		Stages: []catalog.WorkflowStage{
			{
				Name: "build",
				Actions: []catalog.WorkflowAction{
					// go
					{
						ID: gobuild.URI,
					},
					// java
					{
						ID: gradlebuild.URI,
					},
					{
						ID: mavenbuild.URI,
					},
					// dotnet
					{
						ID: dotnetbuild.URI,
					},
					// python
					{
						ID: poetrybuild.URI,
					},
					{
						ID: uvbuild.URI,
					},
					// node
					{
						ID: npmbuild.URI,
					},
					// rust
					{
						ID: cargobuild.URI,
					},
					// helm
					{
						ID: helmbuild.URI,
					},
					// static sites
					{
						ID: hugobuild.URI,
					},
					{
						ID: rspressbuild.URI,
					},
				},
			},
			{
				Name: "test",
				Actions: []catalog.WorkflowAction{
					// go
					{
						ID: gotest.URI,
					},
					// java
					{
						ID: gradletest.URI,
					},
					{
						ID: maventest.URI,
					},
					// dotnet
					{
						ID: dotnettest.URI,
					},
					// python
					{
						ID: poetrytest.URI,
					},
					{
						ID: uvtest.URI,
					},
					// node
					{
						ID: npmtest.URI,
					},
					// rust
					{
						ID: cargotest.URI,
					},
				},
			},
			{
				Name: "lint",
				Rules: []catalog.WorkflowRule{
					{
						Type:       "cel",
						Expression: `CID_WORKFLOW_TYPE != "release"`,
					},
				},
				Actions: []catalog.WorkflowAction{
					// go
					{
						ID: golangcilint.URI,
					},
					// node
					{
						ID: npmlint.URI,
					},
					// helm
					{
						ID: helmlint.URI,
					},
					{
						ID: helmfilelint.URI,
					},
					// ansible
					{
						ID: ansiblelint.URI,
					},
					// renovate
					/*
						{
							ID: renovatelint.URI,
						},
					*/
				},
			},
			{
				Name: "package",
				Actions: []catalog.WorkflowAction{
					// sbom
					{
						ID: syftsbom.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
					// merges syft and build plugin sboms into the cid sbom (spdx 3 + cyclonedx export)
					{
						ID: sbommerge.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
					// signs the maven bundles of a release (published by gradle-publish, release asset)
					{
						ID: mavenbundlesign.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
				},
			},
			{
				Name: "scan",
				Actions: []catalog.WorkflowAction{
					// secret scanning
					// {
					// 	ID: gitleaksscan.URI,
					// },
					{
						ID: betterleaksscan.URI,
					},
					{
						ID: semgrepscan.URI,
					},
					// {
					// 	ID: trivyfsscan.URI,
					// },
					// sonarqube
					{
						ID: sonarqubescan.URI,
					},
					// malware scan of release binaries, before they are published
					{
						ID: virustotalscan.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: releaseBinariesExpression,
							},
						},
					},
					// zizmor
					/*
						{
							ID: zizmorscan.URI,
						},
					*/
					// reporting
					/*
						{
							ID: githubprcomment.URI,
							Rules: []catalog.WorkflowRule{
								{
									Type:       "cel",
									Expression: `CID_WORKFLOW_TYPE == "pull-request"`,
								},
							},
						},*/
					/*
						{
							ID: codecovupload.URI,
						},
					*/
				},
			},
			{
				Name: "publish",
				Rules: []catalog.WorkflowRule{
					{
						Type:       "cel",
						Expression: `CID_WORKFLOW_TYPE == "main" || CID_WORKFLOW_TYPE == "release"`,
					},
				},
				Actions: []catalog.WorkflowAction{
					// java library - publish
					{
						ID: gradlepublish.URI,
					},
					{
						ID: mavenpublish.URI,
					},
					// helm charts
					{
						ID: helmpublishnexus.URI,
					},
					{
						ID: helmpublishregistry.URI,
					},
					// checksum
					{
						ID: checksumartifacts.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: releaseBinariesExpression,
							},
						},
					},
					// sign
					{
						ID: signartifacts.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: releaseSignExpression,
							},
						},
					},
					{
						ID: sigstoresign.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: releaseSignExpression,
							},
						},
					},
					// changelog
					{
						ID: changeloggenerate.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
					// release
					{
						ID: githubreleasepublish.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
					{
						ID: gitlabreleasepublish.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
					// pages (released versions only)
					{
						ID: githubpagespublish.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
					{
						ID: gitlabpagespublish.URI,
						Rules: []catalog.WorkflowRule{
							{
								Type:       "cel",
								Expression: `CID_WORKFLOW_TYPE == "release"`,
							},
						},
					},
				},
			},
			{
				Name: "deploy",
				Rules: []catalog.WorkflowRule{
					{
						Type:       "cel",
						Expression: `CID_WORKFLOW_TYPE == "release"`,
					},
				},
				Actions: []catalog.WorkflowAction{
					// ansible
					{
						ID: ansibledeploy.URI,
					},
					// helm
					{
						ID: helmdeploy.URI,
					},
					{
						ID: helmfiledeploy.URI,
					},
				},
			},
		},
	})

	return workflows
}
