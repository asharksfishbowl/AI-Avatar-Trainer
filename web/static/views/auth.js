// @ts-check
/** Sign in, first-run setup, accepting an invite, and the account page. */
import { api, errMsg, field, h, mount, toast } from "../lib/dom.js";
import { app } from "../lib/state.js";

const MIN_PASSWORD = 10;

/** @param {Record<string, any>} [attrs] */
const input = (attrs) => /** @type {HTMLInputElement} */ (h("input", { required: true, ...attrs }));

/**
 * Centered auth card with a form that disables its button while submitting.
 * @param {string} title @param {string|null} intro @param {any[]} fields @param {string} label
 * @param {() => Promise<void>} submit @param {...any} after
 */
function authCard(title, intro, fields, label, submit, ...after) {
  const btn = /** @type {HTMLButtonElement} */ (h("button.btn.primary.big", { type: "submit" }, label));
  return h(
    "form.card.stack.auth-card",
    {
      onsubmit: async (/** @type {Event} */ e) => {
        e.preventDefault();
        btn.disabled = true;
        try {
          await submit();
        } catch (err) {
          toast(errMsg(err), "bad");
        } finally {
          btn.disabled = false;
        }
      },
    },
    h("h1", null, title),
    intro ? h("p.muted", null, intro) : null,
    ...fields,
    btn,
    ...after,
  );
}

/** @param {HTMLInputElement} a @param {HTMLInputElement} b */
function checkPasswords(a, b) {
  if (a.value.length < MIN_PASSWORD) throw new Error(`Use at least ${MIN_PASSWORD} characters for your password.`);
  if (a.value !== b.value) throw new Error("The passwords don't match.");
}

async function signedIn() {
  await app.loadMe();
  await app.refreshOrgs();
  app.go("#/");
}

/** @param {HTMLElement} view */
export function renderLogin(view) {
  const email = input({ type: "email", autocomplete: "username", autofocus: true });
  const password = input({ type: "password", autocomplete: "current-password" });
  const accounts = app.config?.demo?.accounts || [];
  mount(
    view,
    authCard(
      "Sign in",
      null,
      [field("Email", email), field("Password", password)],
      "Sign in",
      async () => {
        await api("/v1/auth/login", { method: "POST", body: { email: email.value.trim(), password: password.value } });
        await signedIn();
      },
      accounts.length
        ? h(
            "div.demo-accounts",
            null,
            h("p.muted.small", null, "Test accounts — tap one to fill the form."),
            accounts.map((/** @type {any} */ a) =>
              h(
                "button.btn.sm",
                {
                  type: "button",
                  onclick: () => {
                    email.value = a.email;
                    password.value = a.password;
                    email.focus();
                  },
                },
                `${a.role}: ${a.email}`,
              ),
            ),
          )
        : null,
      h("p.muted.small", null, "Forgot your password? Ask your training administrator for a new sign-in link."),
    ),
  );
  email.focus();
}

/** @param {HTMLElement} view */
export function renderSetup(view) {
  const name = input({ autocomplete: "name" });
  const email = input({ type: "email", autocomplete: "username" });
  const password = input({ type: "password", autocomplete: "new-password", minlength: MIN_PASSWORD });
  const confirm = input({ type: "password", autocomplete: "new-password" });
  mount(
    view,
    authCard(
      "Welcome! Create the platform admin",
      "This account can create organizations, build courses and invite people. It's only offered once, on a brand-new install.",
      [
        field("Your name", name),
        field("Email", email),
        field("Password", password, `At least ${MIN_PASSWORD} characters.`),
        field("Confirm password", confirm),
      ],
      "Create account",
      async () => {
        checkPasswords(password, confirm);
        await api("/v1/auth/setup", {
          method: "POST",
          body: { name: name.value.trim(), email: email.value.trim(), password: password.value },
        });
        toast("You're all set");
        await signedIn();
      },
    ),
  );
  name.focus();
}

/** @param {HTMLElement} view @param {string} token */
export async function renderInvite(view, token) {
  let info;
  try {
    info = await api(`/v1/auth/invite/${encodeURIComponent(token)}`);
  } catch {
    mount(
      view,
      h(
        "div.card.empty.auth-card",
        null,
        h("h2", null, "This link has expired or was already used"),
        h("p", null, "Ask your training administrator to send you a new one."),
        h("a.btn", { href: "#/login" }, "Go to sign in"),
      ),
    );
    return;
  }
  if (info.org) app.applyBranding(info.org.branding);
  const password = input({ type: "password", autocomplete: "new-password", minlength: MIN_PASSWORD });
  const confirm = input({ type: "password", autocomplete: "new-password" });
  const email = h("input", { type: "email", autocomplete: "username", value: info.email, readonly: true });
  mount(
    view,
    authCard(
      `Welcome, ${info.name.split(" ")[0]}`,
      `Choose a password to finish setting up your ${info.org?.branding?.product_name || info.org?.name || "training"} account.`,
      [field("Email", email), field("New password", password, `At least ${MIN_PASSWORD} characters.`), field("Confirm password", confirm)],
      "Set password and continue",
      async () => {
        checkPasswords(password, confirm);
        await api(`/v1/auth/invite/${encodeURIComponent(token)}`, { method: "POST", body: { password: password.value } });
        await signedIn();
      },
    ),
  );
  password.focus();
}

const ROLE_LABEL = /** @type {Record<string,string>} */ ({
  superadmin: "Platform admin",
  admin: "Admin",
  manager: "Manager",
  learner: "Learner",
});

export function roleLabel(/** @type {string} */ role) {
  return ROLE_LABEL[role] || role;
}

/** @param {HTMLElement} view */
export function renderAccount(view) {
  const me = app.me;
  const current = input({ type: "password", autocomplete: "current-password" });
  const password = input({ type: "password", autocomplete: "new-password", minlength: MIN_PASSWORD });
  const confirm = input({ type: "password", autocomplete: "new-password" });
  mount(
    view,
    h(
      "div.stack.auth-card",
      null,
      h(
        "div.card.stack",
        null,
        h("h1", null, me.name),
        h("div.muted", null, me.email),
        h("div", null, h("span.pill.accent", null, roleLabel(me.role)), app.org && !app.isSuper ? ` at ${app.org.name}` : ""),
      ),
      authCard(
        "Change password",
        "You'll be signed out on your other devices.",
        [field("Current password", current), field("New password", password, `At least ${MIN_PASSWORD} characters.`), field("Confirm new password", confirm)],
        "Change password",
        async () => {
          checkPasswords(password, confirm);
          await api("/v1/auth/password", { method: "POST", body: { current: current.value, new: password.value } });
          for (const el of [current, password, confirm]) el.value = "";
          toast("Password changed");
        },
      ),
    ),
  );
}

export async function signOut() {
  await api("/v1/auth/logout", { method: "POST" }).catch(() => null);
  app.me = null;
  app.org = null;
  await app.refreshOrgs();
  app.applyBranding(null);
  app.go("#/login");
}
