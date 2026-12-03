import { api, dashboards, saveToken } from "./api.js";

const form = document.querySelector("#login");
const status = document.querySelector("#status");
const button = form.querySelector("button");

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  status.textContent = "";
  button.disabled = true;
  try {
    const body = Object.fromEntries(new FormData(form));
    const { token, user } = await api("/api/auth/login", { method: "POST", body });
    saveToken(token);
    location.replace(dashboards[user.role]);
  } catch (error) {
    status.textContent = error.message;
  } finally {
    button.disabled = false;
  }
});
