window.onload = function () {
  function endpoint(url) {
    const parsed = new URL(url, window.location.href);
    return parsed.origin === window.location.origin ? parsed.pathname : "";
  }

  function bearer(value) {
    return "Bearer " + value.trim().replace(/^(Bearer\s+)+/i, "");
  }

  // Remove expired credentials before Swagger restores its saved authorization.
  // Decoding here is only for UI cleanup; the API still verifies the JWT.
  function removeExpiredAuthorization() {
    try {
      const saved = JSON.parse(window.localStorage.getItem("authorized") || "{}");
      if (!saved.BearerAuth) return;
      const value = bearer(saved.BearerAuth.value).slice(7);
      let expired = true;
      try {
        const payload = value.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
        const claims = JSON.parse(window.atob(payload));
        expired = !Number.isFinite(claims.exp) || claims.exp * 1000 <= Date.now();
      } catch (_) {
        // Malformed saved credentials must not be restored.
      }
      if (expired) {
        delete saved.BearerAuth;
        window.localStorage.setItem("authorized", JSON.stringify(saved));
      }
    } catch (_) {
      // Browser storage can be unavailable; keep Swagger usable in that case.
    }
  }

  function clearAuthorization() {
    window.ui.authActions.logout(["BearerAuth"]);
    window.ui.authActions.persistAuthorizationIfNeeded();
  }

  removeExpiredAuthorization();

  const tagOrder = [
    "Job seekers", "Parents", "Individual employers", "Legal employers", "Admin",
    "Signup review", "Password reset", "Skills", "Opportunities",
    "Employer finance", "Job seeker finance", "Admin finance",
    "Work postings", "Employer postings", "Internship postings", "Job applications",
    "Employer work agreements", "Job seeker work agreements", "Parent work agreements", "Admin work agreements",
    "Employer work collaborations", "Job seeker work collaborations", "Admin work collaborations",
    "Internship agreements", "Internship funding", "Internship courses", "Internship learning",
    "Internship execution", "Internship completion", "Ticket",
  ];
  const workFlowOrder = {
    "employer/work-agreements": [
      "get", "get /{id}", "get /{id}/chat/messages", "get /{id}/chat/ws",
      "put /{id}/terms", "put /{id}/terms/cancellation", "put /{id}/delivery-plan", "put /{id}/final-approval",
    ],
    "job-seekers/work-agreements": [
      "get", "get /{id}", "get /{id}/chat/messages", "get /{id}/chat/ws",
      "put /{id}/terms/approval", "put /{id}/delivery-plan/review", "put /{id}/final-approval",
    ],
    "parents/work-agreements": ["get /{id}", "put /{id}/parent-decision"],
    "admin/work-agreements": ["get /{id}"],
    "employer/work-collaborations": [
      "get", "get /{id}",
      "get /{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId}",
      "put /{id}/versions/{version}/submissions/{attempt}/review", "post /{id}/ratings", "get /{id}/ratings",
    ],
    "job-seekers/work-collaborations": [
      "get", "get /{id}", "put /{id}/versions/{version}/submissions/{attempt}",
      "get /{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId}",
      "post /{id}/ratings", "get /{id}/ratings",
    ],
    "admin/work-collaborations": [
      "get /{id}", "get /{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId}",
      "get /{id}/ratings",
    ],
  };
  const operationOrder = [
    "get /employer/finance/summary",
    "get /employer/finance/transactions",
    "get /employer/finance/transactions/{id}",
    "get /employer/finance/invoices",
    "get /employer/finance/invoices/{id}/print",
    "post /employer/finance/top-ups",
    "get /employer/finance/top-ups/{id}",
    "post /employer/finance/top-ups/{id}/verify",
    "post /employer/finance/contracts/{id}/fund",
    "get /job-seekers/finance/summary",
    "get /job-seekers/finance/transactions",
    "get /job-seekers/finance/transactions/{id}",
    "get /tickets/categories",
    "get /tickets/options/{category}",
    "post /tickets",
    "get /tickets",
    "get /tickets/{id}",
    "post /tickets/{id}/messages",
    "get /tickets/{id}/messages/{messageId}/attachments/{attachmentId}",
    "get /admin/tickets",
    "put /admin/tickets/{id}/status",
    "post /employer/job-postings/drafts",
    "get /employer/job-postings/{id}",
    "put /employer/job-postings/{id}",
    "put /employer/job-postings/{id}/attachments",
    "post /employer/job-postings/{id}/publish",
    "delete /employer/job-postings/{id}",
    // Review the ad and cover the publication fee before publishing.
    "post /employer/internship-postings/preview",
    "get /employer/posting-publication",
    "post /employer/internship-postings",
    "get /employer/internship-postings/{id}",
    "put /employer/internship-postings/{id}",
    "delete /employer/internship-postings/{id}",
    "post /job-seekers/opportunities/{id}/applications",
    "get /employer/applications",
    "get /employer/applications/{id}",
    "get /employer/applications/{id}/resume",
    "get /employer/applications/{id}/portfolio",
    "put /employer/applications/{id}/decision",

    // Review and revise the accepted application before approvals and signatures.
    "get /employer/contracts",
    "get /job-seekers/contracts",
    "get /contracts/{id}",
    "get /contracts/{id}/versions",
    "post /contracts/{id}/internship-comments",
    "put /contracts/{id}/internship-revision",
    "put /job-seekers/contracts/{id}/decision",
    "put /parents/contract-approvals/{id}/decision",
    "put /contracts/{id}/internship-signature",
    "get /contracts/{id}/internship-agreement",
    "put /contracts/{id}/internship-withdrawal",
    "put /employer/contracts/{id}/cancellation",
    "get /contracts/{id}/change-requests",
    "post /contracts/{id}/change-requests",
    "put /contracts/{id}/change-requests/{requestId}/decision",

    "get /contracts/{id}/payment-schedule",
    "post /employer/contracts/{id}/payments",
    "post /employer/contracts/{id}/installments/{installmentId}/payments",
    "post /employer/contracts/{id}/change-requests/{requestId}/payments",
    "post /payments/callback/gateway",
    "put /job-seekers/contracts/{id}/cancellation",
    "get /employer/internship-postings/{id}/enrollments",
    "get /job-seekers/internships",

    "get /employer/internship-postings/{id}/learning",
    "put /employer/internship-postings/{id}/learning",
    "post /employer/internship-postings/{id}/learning/lessons/{lessonId}/resources",
    "get /employer/internship-postings/{id}/learning/resources/{resourceId}",
    "get /job-seekers/internships/{id}/learning",
    "get /job-seekers/internships/{id}/learning/resources/{resourceId}",
    "put /job-seekers/internships/{id}/learning/lessons/{lessonId}/read",
    "delete /employer/internship-postings/{id}/learning/resources/{resourceId}",

    "post /contracts/{id}/internship-activities",
    "post /job-seekers/contracts/{id}/deliveries",
    "post /employer/contracts/{id}/delivery-receipts",
    "get /contracts/{id}/deliveries",
    "get /contracts/{id}/deliveries/{deliveryId}/attachments/{attachmentId}",
    "put /employer/contracts/{id}/deliveries/{deliveryId}/decision",
    "post /contracts/{id}/internship-deadlines",
    "put /contracts/{id}/internship-deadlines/{requestId}/decision",
    "post /contracts/{id}/reports",
    "get /contracts/{id}/reports",
    "post /contracts/{id}/disputes",
    "get /contracts/{id}/disputes",

    "put /contracts/{id}/internship-partial-completion",
    "get /contracts/{id}/settlement",
    "post /admin/contracts/{id}/settlement",
    "post /contracts/{id}/ratings",
    "get /contracts/{id}/ratings",
    "get /contracts/{id}/internship-certificate",
    "get /internship-certificates/{code}",
    ...Object.entries(workFlowOrder).flatMap(([group, operations]) =>
      operations.map(operation => {
        const [method, suffix = ""] = operation.split(" ");
        return method + " /" + group + suffix;
      })
    ),
    "get /job-seekers/signup-options",
    "post /job-seekers/signup",
    "post /job-seekers/verify-otp",
    "post /job-seekers/otp",
    "post /job-seekers/login",
    "post /job-seekers/parent-approval/registered",
    "post /job-seekers/parent-approval/invite",
    "get /job-seekers/parent-approval/request",
    "get /job-seekers/me",
    "get /job-seekers/documents/video",
    "post /job-seekers/phone-change",
    "post /job-seekers/phone-change/verify",
    "post /job-seekers/logout",
    "delete /job-seekers/me",
    "post /parents/invitations/validate",
    "post /parents/signup",
    "post /parents/verify-otp",
    "post /parents/otp",
    "post /parents/login",
    "get /parents/me",
    "get /parents/children",
    "get /parents/connection-requests",
    "post /parents/connection-requests/{job_seeker_id}/decision",
    "get /parents/contract-approvals",
    "post /parents/logout",
    ...["individual-employers", "legal-employers"].flatMap(group => [
      "get /" + group + "/signup-options",
      "post /" + group + "/signup",
      "post /" + group + "/verify-otp",
      "post /" + group + "/otp",
      "post /" + group + "/login",
      "get /" + group + "/me",
      "get /" + group + "/documents/{kind}",
      "post /" + group + "/logout",
    ]),
    ...["job-seekers", "parents", "individual-employers", "legal-employers"].flatMap(group =>
      ["forgot-password", "verify-reset-otp", "reset-password"].map(step => "post /" + group + "/" + step)),
    ...["job-seekers", "parents", "individual-employers", "legal-employers"].flatMap(group => [
      "get /" + group + "/signup/status",
      "get /" + group + "/signup",
      "put /" + group + "/signup",
    ]),
    "post /admin/login",
    "get /admin/signup-correction-fields",
    "get /admin/job-seekers",
    "get /admin/job-seekers/{id}",
    "get /admin/job-seekers/{id}/documents/video",
    "post /admin/job-seekers/{id}/review",
    "get /admin/parents",
    "get /admin/parents/{id}",
    "get /admin/parents/{id}/documents/{kind}",
    "post /admin/parents/{id}/review",
    "get /admin/employers",
    "get /admin/employers/{id}",
    "get /admin/employers/{id}/documents/{kind}",
    "post /admin/employers/{id}/review",
    "get /admin/contracts",
  ];
  function rank(list, key) {
    const index = list.indexOf(key);
    return index === -1 ? list.length : index;
  }

  window.ui = SwaggerUIBundle({
    url: "/swagger/doc.json",
    dom_id: "#swagger-ui",
    validatorUrl: null,
    persistAuthorization: true,
    presets: [SwaggerUIBundle.presets.apis, SwaggerUIStandalonePreset],
    plugins: [SwaggerUIBundle.plugins.DownloadUrl],
    layout: "StandaloneLayout",
    docExpansion: "list",
    deepLinking: true,
    defaultModelsExpandDepth: -1,
    tagsSorter: (a, b) => rank(tagOrder, a) - rank(tagOrder, b),
    operationsSorter: (a, b) =>
      rank(operationOrder, a.get("method").toLowerCase() + " " + a.get("path")) -
      rank(operationOrder, b.get("method").toLowerCase() + " " + b.get("path")),
    requestInterceptor: function (request) {
      if (/^\/v1\/(job-seekers|parents|individual-employers|legal-employers|employer|admin|contracts)\//.test(endpoint(request.url))) {
        for (const name of Object.keys(request.headers || {})) {
          if (name.toLowerCase() === "authorization" && request.headers[name]) {
            request.headers[name] = bearer(request.headers[name]);
          }
        }
      }
      return request;
    },
    responseInterceptor: function (response) {
      const path = endpoint(response.url);
      if (/^(\/v1\/(job-seekers|parents|individual-employers|legal-employers|admin)\/login)$/.test(path) && response.status === 200) {
        const body = response.obj || JSON.parse(response.text);
        if (typeof body.access_token === "string" && body.access_token) {
          window.ui.preauthorizeApiKey("BearerAuth", bearer(body.access_token));
          window.ui.authActions.persistAuthorizationIfNeeded();
        }
      }
      if (/^(\/v1\/(job-seekers|parents|individual-employers|legal-employers|admin)\/logout)$/.test(path) && response.status === 204) {
        clearAuthorization();
      }
      if (/^\/v1\/(job-seekers|parents|individual-employers|legal-employers|admin)\/(me|logout|children|connection-requests(?:\/\d+\/decision)?|signup(?:\/status)?|documents\/[^/]+)$/.test(path) && response.status === 401) {
        clearAuthorization();
      }
      return response;
    },
  });
};
