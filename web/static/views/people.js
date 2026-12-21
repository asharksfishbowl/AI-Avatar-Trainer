// @ts-check
/** People: invite learners and staff, change roles, disable accounts, send new sign-in links. */
import { api, errMsg, field, fmtDate, h, modal, mount, toast } from "../lib/dom.js";
import { app } from "../lib/state.js";
import { idLabel } from "./catalog.js";
import { roleLabel } from "./auth.js";

const ROLES = [
  ["learner", "Learner — takes courses"],
  ["manager", "Manager — also sees reports and learner records"],
  ["admin", "Admin — also builds courses, branding and people"],
];

/** @param {string} token */
function inviteLink(token) {
  return `${location.origin}/#/invite/${token}`;
}

/** Shows a one-time sign-in link to hand to the person. @param {any} user @param {string} token @param {boolean} fresh */
function showLink(user, token, fresh) {
  const link = /** @type {HTMLInputElement} */ (h("input", { value: inviteLink(token), readonly: true, onfocus: (/** @type {any} */ e) => e.target.select() }));
  const close = modal(
    h("h2", null, fresh ? `${user.name} was added` : `New sign-in link for ${user.name}`),
    h("p.muted", null, `Send this link to ${user.email}. It lets them choose a password, works once, and expires in 7 days.`),
    h(
      "div.row",
      null,
      link,
      h(
        "button.btn.primary",
        {
          onclick: async () => {
            try {
              await navigator.clipboard.writeText(link.value);
              toast("Link copied");
            } catch {
              link.select();
              toast("Press Ctrl+C / ⌘C to copy", "bad");
            }
          },
        },
        "Copy link",
      ),
    ),
    fresh ? null : h("p.muted.small", null, "Any older links for this person stop working."),
    h("div.row.end", { style: { marginTop: "16px" } }, h("button.btn", { onclick: () => close() }, "Done")),
  );
  link.focus();
}

/** @param {HTMLElement} view */
export async function renderPeople(view) {
  const org = app.org;
  let { users } = await api(`/v1/orgs/${org.id}/users`);
  let filter = "";

  const tbody = h("tbody");
  const draw = () => {
    const q = filter.toLowerCase();
    const rows = users.filter((/** @type {any} */ u) => !q || `${u.name} ${u.email} ${u.employee_id || ""}`.toLowerCase().includes(q));
    mount(
      tbody,
      rows.length
        ? rows.map(row)
        : h("tr", null, h("td", { colspan: 5 }, h("div.empty", null, users.length ? "No matches." : "No one here yet. Invite your first learner above."))),
    );
  };

  /** @param {any} updated */
  const replace = (updated) => {
    users = users.map((/** @type {any} */ u) => (u.id === updated.id ? updated : u));
    draw();
  };

  /** @param {any} u @param {any} body @param {string} msg */
  async function update(u, body, msg) {
    try {
      replace((await api(`/v1/users/${u.id}`, { method: "PUT", body })).user);
      toast(msg);
    } catch (err) {
      toast(errMsg(err), "bad");
      draw();
    }
  }

  /** @param {any} u */
  function row(u) {
    const self = u.id === app.me.id;
    const role = /** @type {HTMLSelectElement} */ (
      h(
        "select",
        { class: "role-select", disabled: self, onchange: () => update(u, { role: role.value }, `${u.name} is now ${roleLabel(role.value).toLowerCase()}`) },
        ROLES.map(([v]) => h("option", { value: v, selected: v === u.role }, roleLabel(v))),
      )
    );
    const status = u.disabled
      ? h("span.pill.bad", null, "Disabled")
      : u.pending
        ? h("span.pill.warn", null, "Invited")
        : h("span.pill.ok", null, "Active");
    return h(
      "tr",
      null,
      h("td", null, h("strong", null, u.name), self ? h("span.muted.small", null, " (you)") : null, h("div.muted.small", null, u.email), u.employee_id ? h("div.muted.small", null, `${idLabel()}: ${u.employee_id}`) : null),
      h("td", null, role),
      h("td", null, status),
      h("td", null, u.last_login_at ? fmtDate(u.last_login_at) : "Never"),
      h(
        "td.row.end",
        null,
        h(
          "button.btn.sm",
          {
            disabled: u.disabled,
            title: "Make a new one-time link for setting a password",
            onclick: async () => {
              try {
                const res = await api(`/v1/users/${u.id}/invite`, { method: "POST" });
                showLink(res.user, res.invite_token, false);
              } catch (err) {
                toast(errMsg(err), "bad");
              }
            },
          },
          u.pending ? "Invite link" : "Reset link",
        ),
        self
          ? null
          : h(
              "button.btn.sm",
              { class: u.disabled ? "" : "danger", onclick: () => update(u, { disabled: !u.disabled }, u.disabled ? `${u.name} can sign in again` : `${u.name} can no longer sign in`) },
              u.disabled ? "Enable" : "Disable",
            ),
      ),
    );
  }

  const name = /** @type {HTMLInputElement} */ (h("input", { required: true, placeholder: "Full name" }));
  const email = /** @type {HTMLInputElement} */ (h("input", { type: "email", required: true, placeholder: "name@work.com" }));
  const empId = /** @type {HTMLInputElement} */ (h("input", { placeholder: "Optional" }));
  const role = /** @type {HTMLSelectElement} */ (h("select", null, ROLES.map(([v, l]) => h("option", { value: v }, l))));
  const addBtn = /** @type {HTMLButtonElement} */ (h("button.btn.primary", { type: "submit" }, "Invite"));

  mount(
    view,
    h(
      "div.page-head",
      null,
      h("div", null, h("h1", null, "People"), h("p.muted", null, `Everyone who can sign in to ${org.branding?.product_name || org.name}.`)),
    ),
    h(
      "form.card.stack",
      {
        style: { marginBottom: "24px" },
        onsubmit: async (/** @type {Event} */ e) => {
          e.preventDefault();
          addBtn.disabled = true;
          try {
            const res = await api(`/v1/orgs/${org.id}/users`, {
              method: "POST",
              body: { name: name.value.trim(), email: email.value.trim(), employee_id: empId.value.trim(), role: role.value },
            });
            users = [...users, res.user];
            draw();
            for (const el of [name, email, empId]) el.value = "";
            showLink(res.user, res.invite_token, true);
          } catch (err) {
            toast(errMsg(err), "bad");
          } finally {
            addBtn.disabled = false;
          }
        },
      },
      h("h3", null, "Invite someone"),
      h(
        "div.grid.people-form",
        null,
        field("Name", name),
        field("Work email", email),
        field(idLabel(), empId),
        field("Role", role),
      ),
      h("div.row.end", null, addBtn),
    ),
    h(
      "div.card.flat",
      null,
      h(
        "div.row.between",
        { style: { marginBottom: "10px" } },
        h("strong", null, `${users.length} ${users.length === 1 ? "person" : "people"}`),
        h("input", { type: "search", placeholder: "Search name, email or ID", class: "grow-field", oninput: (/** @type {any} */ e) => ((filter = e.target.value), draw()) }),
      ),
      h("div.table-scroll", null, h("table", null, h("thead", null, h("tr", null, h("th", null, "Person"), h("th", null, "Role"), h("th", null, "Status"), h("th", null, "Last sign-in"), h("th", null, ""))), tbody)),
    ),
  );
  draw();
}
