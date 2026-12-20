// @ts-check
/** White-label branding editor with live preview. */
import { api, bind, errMsg, field, h, mount, toast } from "../lib/dom.js";
import { app } from "../lib/state.js";

const SWATCH = /** @type {Record<string,string>} */ ({
  blue: "#2563eb",
  navy: "#1e3a8a",
  teal: "#0f766e",
  emerald: "#047857",
  crimson: "#b91c1c",
  violet: "#6d28d9",
  amber: "#b45309",
  slate: "#334155",
});

/** @param {HTMLElement} view */
export function renderBranding(view) {
  const saved = app.org;
  /** @type {any} */
  const o = JSON.parse(JSON.stringify(saved));
  o.branding ||= {};
  const b = o.branding;
  const preview = () => app.applyBranding(b);

  const swatches = h("div.swatches");
  const drawSwatches = () =>
    mount(
      swatches,
      (app.config.themes || Object.keys(SWATCH)).map((/** @type {string} */ t) =>
        h("button.swatch", {
          type: "button",
          title: t,
          class: !b.accent && b.theme === t ? "is-active" : "",
          style: { background: SWATCH[t] },
          onclick: () => {
            b.theme = t;
            b.accent = "";
            accent.value = SWATCH[t];
            drawSwatches();
            preview();
          },
        }),
      ),
    );
  const accent = /** @type {HTMLInputElement} */ (h("input", { type: "color", value: b.accent || SWATCH[b.theme] || SWATCH.blue }));
  accent.addEventListener("input", () => {
    b.accent = accent.value;
    drawSwatches();
    preview();
  });
  drawSwatches();

  const pageBg = colorChoice(b, "background", (b.mode || "light") === "dark" ? "#0b1120" : "#f5f7fb", preview);
  const avatarBg = colorChoice(b, "avatar_background", "#0b1120", preview);
  const avatarImage = bind(b, "avatar_background_url", { onchange: preview, placeholder: "https://…/office.jpg" });

  const mode = h(
    "div.row",
    null,
    ["light", "dark"].map((m) =>
      h(
        "label.row.small",
        { style: { gap: "6px" } },
        h("input", {
          type: "radio",
          name: "mode",
          checked: (b.mode || "light") === m,
          onchange: () => {
            b.mode = m;
            localStorage.removeItem("mode");
            preview();
          },
        }),
        m === "light" ? "Light" : "Dark",
      ),
    ),
  );

  async function save() {
    try {
      const updated = await api(`/v1/orgs/${o.id}`, { method: "PUT", body: o });
      await app.refreshOrgs();
      app.setOrg(updated);
      toast("Branding saved");
    } catch (err) {
      toast(errMsg(err), "bad");
    }
  }

  mount(
    view,
    h(
      "div.page-head",
      null,
      h("div", null, h("h1", null, "Branding"), h("p.muted", null, "Make the academy look like your organization. Changes preview instantly.")),
      h("div.row", null, h("button.btn", { onclick: () => (app.applyBranding(saved.branding), app.go(location.hash)) }, "Discard"), h("button.btn.primary", { onclick: save }, "Save branding")),
    ),
    h(
      "div.grid.two",
      { style: { alignItems: "start" } },
      h(
        "div.card.stack",
        null,
        h("h2", null, "Organization"),
        field("Organization name", bind(o, "name")),
        field(
          "Industry",
          bind(o, "industry", {
            type: "select",
            options: [
              ["law_enforcement", "Law enforcement"],
              ["legal", "Law firm / legal"],
              ["corporate", "Corporate / HR"],
              ["healthcare", "Healthcare"],
              ["other", "Other"],
            ],
          }),
          "Adjusts wording such as “Badge number” vs “Employee ID”.",
        ),
        field("Academy name", bind(b, "product_name", { onchange: preview }), "Shown in the header, browser tab and certificates."),
        field("Logo URL", bind(b, "logo_url", { onchange: preview, placeholder: "https://…/logo.png" }), "A PNG or SVG with a transparent background works best."),
        field("Certificate signer", bind(b, "certificate_signer", { placeholder: "e.g. Chief of Police, Director of Training" })),
        field("Support email", bind(b, "support_email", { type: "email", placeholder: "training@example.com" })),
      ),
      h(
        "div.card.stack",
        null,
        h("h2", null, "Colors"),
        h("div", null, h("div", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "8px" } }, "Theme"), swatches),
        h("div.row", null, accent, h("div.muted.small", null, "Custom accent color — overrides the theme.")),
        h("div", null, h("div", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "8px" } }, "Page background"), pageBg, h("p.muted.small", null, "Optional. Default keeps the light or dark appearance.")),
        h("div", null, h("div", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "8px" } }, "Player frame"), avatarBg),
        field("Player background image", avatarImage, "Optional. Fills the lesson and live avatar frame, including the bars around a video. Dark colors keep the white captions readable."),
        h("div", null, h("div", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "8px" } }, "Default appearance"), mode),
        h("h3", { style: { marginTop: "10px" } }, "Preview"),
        h(
          "div.card.soft.stack",
          null,
          h("div.row", null, h("span.pill.accent", null, "Lesson · 2 of 8"), h("span.pill.ok", null, "Passed")),
          h("strong", null, "The CALM method"),
          h("div.progress", null, h("div", { style: { width: "60%" } })),
          h("div.row", null, h("button.btn.primary.sm", { type: "button" }, "Continue →"), h("button.btn.sm", { type: "button" }, "💬 Ask the instructor")),
          h("div.screen", { style: { marginTop: "8px" } }, h("div.presenter", null, h("div.face", null, "A"), h("div.small", null, "Player frame"))),
        ),
      ),
    ),
  );
  return () => {
    if (app.org?.id === saved.id) app.applyBranding(app.org.branding);
  };
}

/**
 * @param {any} branding
 * @param {string} key
 * @param {string} fallback
 * @param {() => void} preview
 */
function colorChoice(branding, key, fallback, preview) {
  const input = /** @type {HTMLInputElement} */ (h("input", { type: "color", value: branding[key] || fallback }));
  input.addEventListener("input", () => {
    branding[key] = input.value;
    preview();
  });
  const clear = h("button.btn.sm", {
    type: "button",
    onclick: () => {
      branding[key] = "";
      input.value = fallback;
      preview();
    },
  }, "Default");
  return h("div.row", null, input, clear);
}
