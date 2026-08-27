// Copyright 2025 Laszlo Consulting Kft.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func apiGroup(name string, preferred string, versions ...string) metav1.APIGroup {
	group := metav1.APIGroup{
		Name:             name,
		PreferredVersion: metav1.GroupVersionForDiscovery{GroupVersion: name + "/" + preferred, Version: preferred},
	}
	for _, v := range versions {
		group.Versions = append(group.Versions, metav1.GroupVersionForDiscovery{GroupVersion: name + "/" + v, Version: v})
	}
	return group
}

func resourceList(groupVersion string, resources ...metav1.APIResource) *metav1.APIResourceList {
	return &metav1.APIResourceList{GroupVersion: groupVersion, APIResources: resources}
}

func resource(name, kind string) metav1.APIResource {
	return metav1.APIResource{Name: name, Kind: kind, Namespaced: true}
}

func TestGroupVersionsPreferredFirst(t *testing.T) {
	group := apiGroup("source.toolkit.fluxcd.io", "v1", "v1", "v1beta2")

	got := groupVersionsPreferredFirst(group)

	want := []string{"v1", "v1beta2"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}
}

// Flux 2.8 removed source.toolkit.fluxcd.io/v1beta2, so every source kind must resolve to v1.
func TestResolveFluxAPIPathsFlux28(t *testing.T) {
	groups := []metav1.APIGroup{
		apiGroup("source.toolkit.fluxcd.io", "v1", "v1"),
		apiGroup("kustomize.toolkit.fluxcd.io", "v1", "v1"),
		apiGroup("helm.toolkit.fluxcd.io", "v2", "v2"),
		apiGroup("image.toolkit.fluxcd.io", "v1", "v1"),
	}
	lists := map[string]*metav1.APIResourceList{
		"source.toolkit.fluxcd.io/v1": resourceList("source.toolkit.fluxcd.io/v1",
			resource("gitrepositories", "GitRepository"),
			resource("helmrepositories", "HelmRepository"),
			resource("helmcharts", "HelmChart"),
			resource("ocirepositories", "OCIRepository"),
			resource("buckets", "Bucket"),
		),
		"kustomize.toolkit.fluxcd.io/v1": resourceList("kustomize.toolkit.fluxcd.io/v1",
			resource("kustomizations", "Kustomization"),
			resource("kustomizations/status", "Kustomization"),
		),
		"helm.toolkit.fluxcd.io/v2": resourceList("helm.toolkit.fluxcd.io/v2",
			resource("helmreleases", "HelmRelease"),
		),
		"image.toolkit.fluxcd.io/v1": resourceList("image.toolkit.fluxcd.io/v1",
			resource("imagepolicies", "ImagePolicy"),
			resource("imagerepositories", "ImageRepository"),
			resource("imageupdateautomations", "ImageUpdateAutomation"),
		),
	}

	paths := resolveFluxAPIPaths(groups, lookupResources(lists))

	want := map[string]string{
		"GitRepository":         "/apis/source.toolkit.fluxcd.io/v1/namespaces/%s/gitrepositories/%s",
		"HelmRepository":        "/apis/source.toolkit.fluxcd.io/v1/namespaces/%s/helmrepositories/%s",
		"HelmChart":             "/apis/source.toolkit.fluxcd.io/v1/namespaces/%s/helmcharts/%s",
		"OCIRepository":         "/apis/source.toolkit.fluxcd.io/v1/namespaces/%s/ocirepositories/%s",
		"Bucket":                "/apis/source.toolkit.fluxcd.io/v1/namespaces/%s/buckets/%s",
		"Kustomization":         "/apis/kustomize.toolkit.fluxcd.io/v1/namespaces/%s/kustomizations/%s",
		"HelmRelease":           "/apis/helm.toolkit.fluxcd.io/v2/namespaces/%s/helmreleases/%s",
		"ImagePolicy":           "/apis/image.toolkit.fluxcd.io/v1/namespaces/%s/imagepolicies/%s",
		"ImageRepository":       "/apis/image.toolkit.fluxcd.io/v1/namespaces/%s/imagerepositories/%s",
		"ImageUpdateAutomation": "/apis/image.toolkit.fluxcd.io/v1/namespaces/%s/imageupdateautomations/%s",
	}
	for kind, wantPath := range want {
		if paths[kind] != wantPath {
			t.Errorf("kind %s: expected %q, got %q", kind, wantPath, paths[kind])
		}
	}
}

// A kind missing from the group's preferred version must still be resolved from an older
// served version instead of being dropped.
func TestResolveFluxAPIPathsFallsBackToOlderVersion(t *testing.T) {
	groups := []metav1.APIGroup{
		apiGroup("source.toolkit.fluxcd.io", "v1", "v1", "v1beta2"),
	}
	lists := map[string]*metav1.APIResourceList{
		"source.toolkit.fluxcd.io/v1": resourceList("source.toolkit.fluxcd.io/v1",
			resource("gitrepositories", "GitRepository"),
		),
		"source.toolkit.fluxcd.io/v1beta2": resourceList("source.toolkit.fluxcd.io/v1beta2",
			resource("gitrepositories", "GitRepository"),
			resource("ocirepositories", "OCIRepository"),
		),
	}

	paths := resolveFluxAPIPaths(groups, lookupResources(lists))

	if got, want := paths["GitRepository"], "/apis/source.toolkit.fluxcd.io/v1/namespaces/%s/gitrepositories/%s"; got != want {
		t.Errorf("GitRepository: expected %q, got %q", want, got)
	}
	if got, want := paths["OCIRepository"], "/apis/source.toolkit.fluxcd.io/v1beta2/namespaces/%s/ocirepositories/%s"; got != want {
		t.Errorf("OCIRepository: expected %q, got %q", want, got)
	}
}

// Discovery failures for a single group version must not abort the remaining lookups.
func TestResolveFluxAPIPathsSkipsFailingGroupVersion(t *testing.T) {
	groups := []metav1.APIGroup{
		apiGroup("source.toolkit.fluxcd.io", "v1", "v1"),
		apiGroup("kustomize.toolkit.fluxcd.io", "v1", "v1"),
	}
	lists := map[string]*metav1.APIResourceList{
		"kustomize.toolkit.fluxcd.io/v1": resourceList("kustomize.toolkit.fluxcd.io/v1",
			resource("kustomizations", "Kustomization"),
		),
	}

	paths := resolveFluxAPIPaths(groups, lookupResources(lists))

	if _, found := paths["OCIRepository"]; found {
		t.Errorf("expected no path for OCIRepository, got %q", paths["OCIRepository"])
	}
	if got, want := paths["Kustomization"], "/apis/kustomize.toolkit.fluxcd.io/v1/namespaces/%s/kustomizations/%s"; got != want {
		t.Errorf("Kustomization: expected %q, got %q", want, got)
	}
}

func lookupResources(lists map[string]*metav1.APIResourceList) func(string) (*metav1.APIResourceList, error) {
	return func(groupVersion string) (*metav1.APIResourceList, error) {
		list, found := lists[groupVersion]
		if !found {
			return nil, fmt.Errorf("the server could not find the requested resource")
		}
		return list, nil
	}
}
