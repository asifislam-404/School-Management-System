// When serving the client separately, change the URL to match PORT if needed.
const base = location.port === "5500" ? "http://localhost:8080" : "";
const tokenKey = "school_token";

export function saveToken(token) {
  localStorage.setItem(tokenKey, token);
}

export function signOut() {
  localStorage.removeItem(tokenKey);
  location.replace("index.html");
}

export const dashboards = {
  SUPER_ADMIN: "admin.html",
  ADMIN: "admin.html",
  TEACHER: "teacher.html",
  STUDENT: "student.html",
};

export async function api(path, { method = "GET", body } = {}) {
  const headers = {};
  const token = localStorage.getItem(tokenKey);
  if (token) headers.Authorization = "Bearer " + token;
  if (body) headers["Content-Type"] = "application/json";

  const response = await fetch(base + path, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });
  const result = await response.json();
  if (!response.ok || !result.success) {
    const error = new Error(result.error || "Request failed");
    error.status = response.status;
    throw error;
  }
  return result.data;
}
