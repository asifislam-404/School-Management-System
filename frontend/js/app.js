const camera = document.querySelector("#face-camera");
const video = camera.querySelector("video");
const review = document.querySelector("#camera-review");
const status = document.querySelector("#camera-status");
const csrf = document.querySelector('meta[name="csrf-token"]').content;
const session = camera.dataset.session;
const enrolling = camera.dataset.enrollment === "true";
let stream;
let models;

function report(message) {
  status.textContent = message;
}

function button(id, work) {
  const control = document.getElementById(id);
  control.addEventListener("click", async () => {
    control.disabled = true;
    report("");
    try { await work(); }
    catch (error) { report(error.message); }
    finally { control.disabled = false; }
  });
}

function stop() {
  stream?.getTracks().forEach(track => track.stop());
  stream = undefined;
  video.srcObject = null;
  video.hidden = true;
  review.replaceChildren();
}
window.addEventListener("pagehide", stop);

button("camera-start", async () => {
  if (!navigator.mediaDevices?.getUserMedia) throw new Error("Open this page on localhost or HTTPS to use the camera.");
  stop();
  stream = await navigator.mediaDevices.getUserMedia({ video: true });
  video.srcObject = stream;
  video.hidden = false;
});
button("camera-stop", stop);

async function model() {
  if (!models) {
    models = (async () => {
      if (!window.faceapi) {
        await new Promise((resolve, reject) => {
          const script = document.createElement("script");
          script.src = "/vendor/face-api/face-api.min.js";
          script.onload = resolve;
          script.onerror = () => { script.remove(); reject(new Error("Face recognition library could not load.")); };
          document.head.append(script);
        });
      }
      const face = window.faceapi;
      const path = "/vendor/face-api";
      await Promise.all([
        face.nets.tinyFaceDetector.loadFromUri(path),
        face.nets.faceLandmark68TinyNet.loadFromUri(path),
        face.nets.faceRecognitionNet.loadFromUri(path),
      ]);
      return face;
    })().catch(error => { models = undefined; throw error; });
  }
  return models;
}

async function descriptor() {
  if (video.readyState < 2) throw new Error("Start the camera and wait for the video.");
  const face = await model();
  const matches = await face.detectAllFaces(video, new face.TinyFaceDetectorOptions())
    .withFaceLandmarks(true).withFaceDescriptors();
  if (matches.length !== 1) throw new Error("Show exactly one face to the camera.");
  return Array.from(matches[0].descriptor);
}

async function request(path, method = "GET", payload) {
  const response = await fetch("/face/" + path, {
    method, headers: { "X-CSRF-Token": csrf, "Content-Type": "application/json" },
    body: payload ? JSON.stringify(payload) : undefined,
  });
  const result = await response.json();
  if (!response.ok || !result.success) throw new Error(result.error || "Face attendance request failed.");
  return result.data;
}

function confirmation(label, onClick) {
  const control = document.createElement("button");
  control.type = "button";
  control.textContent = label;
  control.addEventListener("click", async () => {
    const buttons = Array.from(review.querySelectorAll("button"));
    buttons.forEach(button => { button.disabled = true; });
    try { await onClick(); }
    catch (error) {
      report(error.message);
      buttons.forEach(button => { button.disabled = false; });
    }
  });
  return control;
}

button("camera-scan", async () => {
  review.replaceChildren();
  if (enrolling) {
    const student = document.querySelector("#camera-student");
    if (!student.reportValidity()) return;
    const id = student.value;
    const face = await descriptor();
    if (student.value !== id) throw new Error("Student selection changed. Capture again.");
    await request("enroll", "POST", { student_id: Number(id), descriptor: face });
    report("Face profile saved.");
    return;
  }
  const [face, students] = await Promise.all([descriptor(), request("roster?id=" + session)]);
  const candidates = students.filter(row => row.descriptor).map(student => {
    const reference = typeof student.descriptor === "string" ? JSON.parse(student.descriptor) : student.descriptor;
    const distance = Math.sqrt(reference.reduce((sum, value, i) => sum + (value - face[i]) ** 2, 0));
    return { student, distance };
  }).sort((a, b) => a.distance - b.distance);
  const best = candidates[0];
  if (!best || best.distance >= .5 || (candidates[1] && candidates[1].distance - best.distance < .05)) {
    report("No clear match. Try another capture.");
    return;
  }
  const match = document.createElement("p");
  match.textContent = "Matched " + best.student.full_name + " · roll " + best.student.roll_no;
  review.append(match);
  for (const [label, value] of [["Confirm present", "PRESENT"], ["Confirm late", "LATE"]]) {
    review.append(confirmation(label, async () => {
      await request("mark?id=" + session, "PUT", { student_id: Number(best.student.student_id), status: value });
      location.reload();
    }));
  }
  review.append(confirmation("Cancel match", () => review.replaceChildren()));
});
