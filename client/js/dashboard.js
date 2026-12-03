import { api, dashboards, signOut } from "./api.js";

const page = document.querySelector(".layout");
const form = document.querySelector("#create-admin");

async function loadAdmins() {
  const list = document.querySelector("#admins");
  const status = document.querySelector("#list-status");
  try {
    const users = await api("/api/admin/users?role=ADMIN");
    list.replaceChildren(...users.map(({ full_name, email }) => {
      const item = document.createElement("li");
      item.textContent = full_name + " (" + email + ")";
      return item;
    }));
    status.textContent = users.length ? "" : "No assistant admins yet.";
  } catch (error) {
    if (error.status === 401 || error.status === 403) return signOut();
    status.textContent = error.message;
  }
}

async function init() {
  let user;
  try {
    user = await api("/api/auth/me");
  } catch {
    return signOut();
  }
  if (dashboards[user.role] !== page.dataset.page) return signOut();

  document.querySelector("#user-name").textContent = user.full_name;
  document.querySelector("#user-role").textContent = user.role;
  document.querySelector("#logout").addEventListener("click", signOut);
  page.hidden = false;

  if (user.role !== "SUPER_ADMIN") return;
  document.querySelector("#assistant-link").hidden = false;
  document.querySelector("#assistant-admins").hidden = false;
  await loadAdmins();
}

form?.addEventListener("submit", async (event) => {
  event.preventDefault();
  const status = document.querySelector("#create-status");
  const button = form.querySelector("button");
  status.textContent = "";
  button.disabled = true;
  try {
    const body = Object.fromEntries(new FormData(form));
    await api("/api/admin/sub-admins", { method: "POST", body });
    form.reset();
    status.textContent = "Assistant admin created.";
    await loadAdmins();
  } catch (error) {
    if (error.status === 401 || error.status === 403) return signOut();
    status.textContent = error.message;
  } finally {
    button.disabled = false;
  }
});

init();
