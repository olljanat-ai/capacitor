// Copyright 2026 Laszlo Consulting Kft.
// SPDX-License-Identifier: Apache-2.0

/// <reference lib="deno.ns" />
import { assertEquals } from "@std/assert";
import { findApiResource, getResourceName, getServedApiVersion, splitApiVersion } from "./k8s.ts";

// Discovery only ever reports the versions a cluster still serves. Flux 2.8 removed
// source.toolkit.fluxcd.io/v1beta2, so only v1 shows up for the source group.
const apiResources = [
  { group: "", version: "v1", kind: "Service", name: "services" },
  {
    group: "source.toolkit.fluxcd.io",
    version: "v1",
    kind: "OCIRepository",
    name: "ocirepositories",
    apiPath: "/k8s/apis/source.toolkit.fluxcd.io/v1",
  },
  {
    group: "helm.toolkit.fluxcd.io",
    version: "v2",
    kind: "HelmRelease",
    name: "helmreleases",
    apiPath: "/k8s/apis/helm.toolkit.fluxcd.io/v2",
  },
];

Deno.test("splitApiVersion - splits grouped and core api versions", () => {
  assertEquals(splitApiVersion("source.toolkit.fluxcd.io/v1"), {
    group: "source.toolkit.fluxcd.io",
    version: "v1",
  });
  assertEquals(splitApiVersion("v1"), { group: "", version: "v1" });
  assertEquals(splitApiVersion(""), { group: "", version: "v1" });
});

Deno.test("findApiResource - falls back to a served version when the requested one is gone", () => {
  const removed = findApiResource(apiResources, "source.toolkit.fluxcd.io", "OCIRepository", "v1beta2");
  assertEquals(removed?.version, "v1");

  const exact = findApiResource(apiResources, "helm.toolkit.fluxcd.io", "HelmRelease", "v2");
  assertEquals(exact?.version, "v2");

  assertEquals(findApiResource(apiResources, "source.toolkit.fluxcd.io", "Bucket"), undefined);
});

Deno.test("getServedApiVersion - rewrites removed Flux versions to the served one", () => {
  assertEquals(
    getServedApiVersion("OCIRepository", "source.toolkit.fluxcd.io/v1beta2", apiResources),
    "source.toolkit.fluxcd.io/v1",
  );
  assertEquals(
    getServedApiVersion("HelmRelease", "helm.toolkit.fluxcd.io/v2beta1", apiResources),
    "helm.toolkit.fluxcd.io/v2",
  );
  assertEquals(getServedApiVersion("Service", "v1", apiResources), "v1");
  // Unknown kinds keep whatever the caller had
  assertEquals(
    getServedApiVersion("Terraform", "infra.contrib.fluxcd.io/v1alpha2", apiResources),
    "infra.contrib.fluxcd.io/v1alpha2",
  );
});

Deno.test("getResourceName - resolves the plural for a removed api version", () => {
  assertEquals(
    getResourceName("OCIRepository", "source.toolkit.fluxcd.io/v1beta2", apiResources),
    "ocirepositories",
  );
  assertEquals(getResourceName("Service", "v1", apiResources), "services");
  assertEquals(getResourceName("Widget", "example.com/v1", apiResources), "widgets");
});
