const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { test } = require("node:test");

function setup(storage = new Map()) {
  let config;
  const authorizations = [];
  const logouts = [];
  let authorized = {};
  const ui = {
    preauthorizeApiKey(name, value) { authorized[name] = { value }; authorizations.push({ name, value }); },
    authActions: {
      logout(names) { for (const name of names) delete authorized[name]; logouts.push(Array.from(names)); },
      persistAuthorizationIfNeeded() { if (config.persistAuthorization) storage.set("authorized", JSON.stringify(authorized)); },
    },
  };
  function bundle(options) {
    config = options;
    if (config.persistAuthorization) {
      authorized = JSON.parse(storage.get("authorized") || "{}");
      for (const [name, auth] of Object.entries(authorized)) authorizations.push({ name, value: auth.value });
    }
    return ui;
  }
  bundle.presets = { apis: {} };
  bundle.plugins = { DownloadUrl: {} };
  const window = {
    location: { href: "http://localhost:8081/swagger/index.html", origin: "http://localhost:8081" },
    localStorage: { getItem(key) { return storage.get(key) ?? null; }, setItem(key, value) { storage.set(key, value); } },
    atob(value) { return Buffer.from(value, "base64").toString("binary"); },
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, "initializer.js"), "utf8"), {
    window, URL, SwaggerUIBundle: bundle, SwaggerUIStandalonePreset: {},
  });
  window.onload();
  return { config, authorizations, logouts, storage };
}

test("API groups follow the requested order", () => {
  const { config } = setup();
  const groups = [
    "Job seekers", "Parents", "Individual employers", "Legal employers", "Admin",
    "Signup review", "Password reset", "Skills", "Opportunities",
    "Employer finance", "Job seeker finance", "Admin finance", "Work postings", "Employer postings",
  ];
  assert.deepEqual([...groups].reverse().sort(config.tagsSorter), groups);
});

test("job applications come before employer work agreements", () => {
  const { config } = setup();
  const groups = ["Employer work collaborations", "Employer work agreements", "Job applications"];
  assert.deepEqual(groups.sort(config.tagsSorter), [
    "Job applications", "Employer work agreements", "Employer work collaborations",
  ]);

  const steps = [
    ["get", "/employer/applications"],
    ["get", "/employer/applications/{id}"],
    ["get", "/employer/applications/{id}/resume"],
    ["get", "/employer/applications/{id}/portfolio"],
    ["put", "/employer/applications/{id}/decision"],
  ];
  const operations = steps.map(([method, path]) => ({ get: key => key === "method" ? method : path }));
  assert.deepEqual([...operations].reverse().sort(config.operationsSorter), operations);
});

test("admin login authorizes protected review requests", () => {
  const { config, authorizations } = setup();
  config.responseInterceptor({ url: "/v1/admin/login", status: 200, obj: { access_token: "admin.jwt.token" } });
  assert.deepEqual(authorizations, [{ name: "BearerAuth", value: "Bearer admin.jwt.token" }]);
  const request = { url: "/v1/admin/parents", headers: { Authorization: "admin.jwt.token" } };
  config.requestInterceptor(request);
  assert.equal(request.headers.Authorization, "Bearer admin.jwt.token");
});

test("parent login authorizes consent requests and logout clears authorization", () => {
  const { config, authorizations, logouts } = setup();
  config.responseInterceptor({ url: "/v1/parents/login", status: 200, obj: { access_token: "parent.jwt.token" } });
  assert.deepEqual(authorizations, [{ name: "BearerAuth", value: "Bearer parent.jwt.token" }]);
  const request = { url: "/v1/parents/connection-requests/3/decision", headers: { authorization: "parent.jwt.token" } };
  config.requestInterceptor(request);
  assert.equal(request.headers.authorization, "Bearer parent.jwt.token");
  config.responseInterceptor({ url: "/v1/parents/logout", status: 204 });
  assert.deepEqual(logouts, [["BearerAuth"]]);
});

test("operations follow signup and account workflow rather than alphabetical order", () => {
  const { config } = setup();
  function operation(method, path) { return { get: key => key === "method" ? method : path }; }
  function key(op) { return op.get("method") + " " + op.get("path"); }
  const seeker = [
    operation("delete", "/job-seekers/me"), operation("post", "/job-seekers/logout"),
    operation("get", "/job-seekers/me"), operation("post", "/job-seekers/login"),
    operation("post", "/job-seekers/verify-otp"), operation("post", "/job-seekers/signup"),
    operation("get", "/job-seekers/signup-options"),
  ];
  assert.deepEqual(seeker.sort(config.operationsSorter).map(key), [
    "get /job-seekers/signup-options", "post /job-seekers/signup", "post /job-seekers/verify-otp",
    "post /job-seekers/login", "get /job-seekers/me", "post /job-seekers/logout", "delete /job-seekers/me",
  ]);
  for (const group of ["individual-employers", "legal-employers"]) {
    const operations = ["logout", "login", "verify-otp", "signup"].map(step => operation("post", "/" + group + "/" + step));
    assert.deepEqual(operations.sort(config.operationsSorter).map(key), ["signup", "verify-otp", "login", "logout"].map(step => "post /" + group + "/" + step));
  }
  const parent = ["otp", "verify-otp", "signup", "invitations/validate"].map(step => operation("post", "/parents/" + step));
  assert.deepEqual(parent.sort(config.operationsSorter).map(key), ["invitations/validate", "signup", "verify-otp", "otp"].map(step => "post /parents/" + step));
});

test("successful login automatically authorizes following requests", () => {
  const { config, authorizations } = setup();
  const response = { url: "http://localhost:8081/v1/job-seekers/login", status: 200, obj: { access_token: "test.jwt.token" } };
  assert.equal(config.responseInterceptor(response), response);
  assert.deepEqual(authorizations, [{ name: "BearerAuth", value: "Bearer test.jwt.token" }]);
  assert.equal(config.persistAuthorization, true);
});

test("manual authorization accepts bare tokens and avoids duplicate Bearer prefixes", () => {
  const { config } = setup();
  for (const value of ["test.jwt.token", "Bearer test.jwt.token", "bearer test.jwt.token", "Bearer Bearer test.jwt.token"]) {
    const request = { url: "/v1/job-seekers/me", headers: { authorization: value } };
    assert.equal(config.requestInterceptor(request), request);
    assert.equal(request.headers.authorization, "Bearer test.jwt.token");
  }
});

test("logout clears authorization only after the server confirms revocation", () => {
  const { config, logouts } = setup();
  config.responseInterceptor({ url: "/v1/job-seekers/logout", status: 500 });
  assert.equal(logouts.length, 0);
  config.responseInterceptor({ url: "/v1/job-seekers/logout", status: 204 });
  assert.deepEqual(logouts, [["BearerAuth"]]);
});

test("failed or foreign login responses cannot change authorization", () => {
  const { config, authorizations } = setup();
  config.responseInterceptor({ url: "/v1/job-seekers/login", status: 401 });
  config.responseInterceptor({ url: "https://example.com/v1/job-seekers/login", status: 200, obj: { access_token: "foreign" } });
  assert.equal(authorizations.length, 0);
});

test("login response text is supported when the parsed body is absent", () => {
  const { config, authorizations } = setup();
  config.responseInterceptor({ url: "/v1/job-seekers/login", status: 200, text: JSON.stringify({ access_token: "test.jwt.token" }) });
  assert.deepEqual(authorizations, [{ name: "BearerAuth", value: "Bearer test.jwt.token" }]);
});

function token(exp) {
  return "header." + Buffer.from(JSON.stringify({ exp })).toString("base64url") + ".signature";
}

test("login survives page reload without extending the original expiry", () => {
  const jwt = token(Math.floor(Date.now() / 1000) + 3600);
  const first = setup();
  first.config.responseInterceptor({ url: "/v1/job-seekers/login", status: 200, obj: { access_token: jwt } });
  const second = setup(first.storage);
  assert.deepEqual(second.authorizations, [{ name: "BearerAuth", value: "Bearer " + jwt }]);
});

test("expired or malformed credentials are removed before restoring a page", () => {
  for (const value of [token(Math.floor(Date.now() / 1000) - 1), token(undefined), "invalid-token"]) {
    const storage = new Map([["authorized", JSON.stringify({ BearerAuth: { value: "Bearer " + value }, OtherAuth: { value: "keep" } })]]);
    const state = setup(storage);
    assert.deepEqual(state.authorizations, [{ name: "OtherAuth", value: "keep" }]);
    assert.equal(JSON.parse(storage.get("authorized")).BearerAuth, undefined);
  }
});

test("logout clears saved credentials so refresh cannot restore them", () => {
  const jwt = token(Math.floor(Date.now() / 1000) + 3600);
  const first = setup();
  first.config.responseInterceptor({ url: "/v1/job-seekers/login", status: 200, obj: { access_token: jwt } });
  first.config.responseInterceptor({ url: "/v1/job-seekers/logout", status: 204 });
  assert.deepEqual(setup(first.storage).authorizations, []);
});

test("an unauthorized protected response clears revoked or expired credentials", () => {
  const state = setup();
  state.config.responseInterceptor({ url: "/v1/job-seekers/login", status: 200, obj: { access_token: token(Math.floor(Date.now() / 1000) + 3600) } });
  state.config.responseInterceptor({ url: "/v1/job-seekers/me", status: 401 });
  assert.deepEqual(setup(state.storage).authorizations, []);
});

test("individual employer login, refresh, and logout use the existing authorization flow", () => {
  const jwt = token(Math.floor(Date.now() / 1000) + 3600);
  const state = setup();
  state.config.responseInterceptor({ url: "/v1/individual-employers/login", status: 200, obj: { access_token: jwt } });
  assert.deepEqual(setup(state.storage).authorizations, [{ name: "BearerAuth", value: "Bearer " + jwt }]);
  const request = { url: "/v1/individual-employers/me", headers: { Authorization: jwt } };
  state.config.requestInterceptor(request);
  assert.equal(request.headers.Authorization, "Bearer " + jwt);
  state.config.responseInterceptor({ url: "/v1/individual-employers/logout", status: 204 });
  assert.deepEqual(setup(state.storage).authorizations, []);
});

test("legal employer login, refresh, and logout use the existing authorization flow", () => {
  const jwt = token(Math.floor(Date.now() / 1000) + 3600);
  const state = setup();
  state.config.responseInterceptor({ url: "/v1/legal-employers/login", status: 200, obj: { access_token: jwt } });
  assert.deepEqual(setup(state.storage).authorizations, [{ name: "BearerAuth", value: "Bearer " + jwt }]);
  const request = { url: "/v1/legal-employers/me", headers: { Authorization: jwt } };
  state.config.requestInterceptor(request);
  assert.equal(request.headers.Authorization, "Bearer " + jwt);
  state.config.responseInterceptor({ url: "/v1/legal-employers/logout", status: 204 });
  assert.deepEqual(setup(state.storage).authorizations, []);
});

test("signup review orders tracking, form and correction for each role", () => {
  const { config } = setup();
  const steps = ["get signup/status", "get signup", "put signup"];
  for (const group of ["job-seekers", "parents", "individual-employers", "legal-employers"]) {
    const operations = steps.map(step => {
      const [method, path] = step.split(" ");
      return { get: field => field === "method" ? method : "/" + group + "/" + path };
    });
    const expected = operations.slice();
    assert.deepEqual(operations.reverse().sort(config.operationsSorter), expected);
  }
});

test("signup tracking retains its own credential when account authentication expires", () => {
  const { config, logouts } = setup();
  const request = {
    url: "/v1/job-seekers/signup/status",
    headers: { Authorization: "test.jwt.token", "X-Signup-Tracking-Code": "sample-tracking-code" },
  };
  config.requestInterceptor(request);
  assert.equal(request.headers.Authorization, "Bearer test.jwt.token");
  assert.equal(request.headers["X-Signup-Tracking-Code"], "sample-tracking-code");
  config.responseInterceptor({ url: "/v1/job-seekers/signup", status: 401 });
  assert.deepEqual(logouts, [["BearerAuth"]]);
});

test("internship documentation follows the lifecycle", () => {
  const { config } = setup();
  const groups = [
    "Internship postings", "Job applications", "Internship agreements", "Internship funding",
    "Internship courses", "Internship learning", "Internship execution", "Internship completion",
  ];
  assert.deepEqual([...groups].reverse().sort(config.tagsSorter), groups);

  const steps = [
    "post /employer/internship-postings/preview",
    "post /employer/internship-postings",
    "post /job-seekers/opportunities/{id}/applications",
    "put /employer/applications/{id}/decision",
    "post /contracts/{id}/internship-comments",
    "put /contracts/{id}/internship-revision",
    "put /job-seekers/contracts/{id}/decision",
    "put /parents/contract-approvals/{id}/decision",
    "put /contracts/{id}/internship-signature",
    "post /employer/contracts/{id}/payments",
    "get /employer/internship-postings/{id}/enrollments",
    "get /job-seekers/internships/{id}/learning",
    "post /job-seekers/contracts/{id}/deliveries",
    "put /employer/contracts/{id}/deliveries/{deliveryId}/decision",
    "get /contracts/{id}/settlement",
    "post /contracts/{id}/ratings",
    "get /contracts/{id}/internship-certificate",
  ];
  const operations = steps.map(step => {
    const [method, path] = step.split(" ");
    return { get: field => field === "method" ? method : path };
  });
  assert.deepEqual([...operations].reverse().sort(config.operationsSorter), operations);
});
