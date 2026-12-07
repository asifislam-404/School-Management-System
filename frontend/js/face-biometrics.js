// Browser-side face detection and 128-D biometric embedding extraction using @vladmandic/face-api.
// Raw camera frames are processed strictly in-memory inside the browser; photographs and video are never stored or uploaded.

window.FaceBiometrics = (() => {
  const LOCAL_SCRIPT = "/vendor/face-api/face-api.js";
  const LOCAL_MODELS = "/vendor/face-api/model";
  const CDN_SCRIPT = "https://cdn.jsdelivr.net/npm/@vladmandic/face-api@1.7.14/dist/face-api.js";
  const CDN_MODELS = "https://cdn.jsdelivr.net/npm/@vladmandic/face-api@1.7.14/model";

  let modelsLoaded = false;
  let loadingPromise = null;

  function loadScript(src) {
    return new Promise((resolve, reject) => {
      const s = document.createElement("script");
      s.src = src;
      s.async = true;
      s.onload = () => resolve(true);
      s.onerror = () => reject(new Error("Failed to load " + src));
      document.head.appendChild(s);
    });
  }

  async function ensureLibrary() {
    if (window.faceapi) return;
    try {
      const check = await fetch(LOCAL_SCRIPT, { method: "HEAD" });
      if (check.ok) {
        await loadScript(LOCAL_SCRIPT);
        return;
      }
    } catch (_) { /* fallback to CDN */ }
    await loadScript(CDN_SCRIPT);
  }

  async function ensureModels(onStatus) {
    if (modelsLoaded) return;
    if (loadingPromise) return loadingPromise;

    loadingPromise = (async () => {
      if (onStatus) onStatus("Loading face recognition models...");
      await ensureLibrary();
      let modelBase = CDN_MODELS;
      try {
        const check = await fetch(LOCAL_MODELS + "/tiny_face_detector_model-weights_manifest.json", { method: "HEAD" });
        if (check.ok) modelBase = LOCAL_MODELS;
      } catch (_) { /* use CDN */ }

      await Promise.all([
        window.faceapi.nets.tinyFaceDetector.loadFromUri(modelBase),
        window.faceapi.nets.faceLandmark68Net.loadFromUri(modelBase),
        window.faceapi.nets.faceRecognitionNet.loadFromUri(modelBase),
      ]);
      modelsLoaded = true;
    })().catch((err) => {
      loadingPromise = null;
      throw err;
    });

    return loadingPromise;
  }

  function friendlyCameraError(err) {
    const name = err && err.name ? err.name : "";
    if (name === "NotAllowedError" || name === "PermissionDeniedError") {
      return "Camera permission was denied. Please allow camera access in your browser settings or ask your teacher for manual verification.";
    }
    if (name === "NotFoundError" || name === "DevicesNotFoundError") {
      return "No camera device was found on this computer. Please use manual teacher verification.";
    }
    if (name === "NotReadableError" || name === "TrackStartError") {
      return "Camera is currently in use by another application. Close the other app and try again.";
    }
    if (!window.isSecureContext) {
      return "Camera access requires HTTPS or localhost. Please open the portal via http://localhost or HTTPS.";
    }
    return (err && err.message) || "Unable to access camera.";
  }

  async function startCamera(videoEl) {
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      throw new Error(friendlyCameraError({ name: "Unsupported" }));
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "user", width: { ideal: 640 }, height: { ideal: 480 } },
        audio: false,
      });
      videoEl.srcObject = stream;
      await videoEl.play();
      return stream;
    } catch (err) {
      throw new Error(friendlyCameraError(err));
    }
  }

  function stopCamera(stream, videoEl) {
    if (stream) {
      stream.getTracks().forEach((t) => {
        try { t.stop(); } catch (_) {}
      });
    }
    if (videoEl) {
      videoEl.srcObject = null;
    }
  }

  function drawOverlay(canvas, videoEl, box) {
    if (!canvas || !videoEl) return;
    const w = videoEl.videoWidth || 640;
    const h = videoEl.videoHeight || 480;
    if (canvas.width !== w) canvas.width = w;
    if (canvas.height !== h) canvas.height = h;
    const ctx = canvas.getContext("2d");
    ctx.clearRect(0, 0, w, h);
    if (!box) return;
    ctx.strokeStyle = "#14532d";
    ctx.lineWidth = 3;
    ctx.strokeRect(box.x, box.y, box.width, box.height);
  }

  async function detectSingleDescriptor(videoEl, canvasEl) {
    const opts = new window.faceapi.TinyFaceDetectorOptions({ inputSize: 320, scoreThreshold: 0.5 });
    const detections = await window.faceapi
      .detectAllFaces(videoEl, opts)
      .withFaceLandmarks()
      .withFaceDescriptors();

    if (!detections || detections.length === 0) {
      drawOverlay(canvasEl, videoEl, null);
      throw new Error("No face detected. Please center your face in good lighting and try again.");
    }
    if (detections.length > 1) {
      drawOverlay(canvasEl, videoEl, null);
      throw new Error("Multiple faces detected. Ensure only you are in front of the camera.");
    }
    const d = detections[0];
    if (d.detection.box.width < 70 || d.detection.box.height < 70) {
      drawOverlay(canvasEl, videoEl, d.detection.box);
      throw new Error("Move slightly closer to the camera so your face is clearly visible.");
    }
    drawOverlay(canvasEl, videoEl, d.detection.box);
    return {
      descriptor: Array.from(d.descriptor),
      box: d.detection.box,
    };
  }

  // Captures 2 sequential frames (~300ms apart) to check face consistency and reduce static-image mistakes,
  // then returns the averaged 128-D face embedding.
  async function captureEmbedding(videoEl, canvasEl, onStatus) {
    await ensureModels(onStatus);
    if (!videoEl || videoEl.readyState < 2) {
      throw new Error("Camera preview is not ready yet.");
    }

    if (onStatus) onStatus("Detecting face (frame 1 of 2)...");
    const frame1 = await detectSingleDescriptor(videoEl, canvasEl);

    await new Promise((r) => setTimeout(r, 320));
    if (onStatus) onStatus("Verifying consistency (frame 2 of 2)...");
    const frame2 = await detectSingleDescriptor(videoEl, canvasEl);

    // Ensure the same face remained consistently in frame across both captures
    let sumSq = 0;
    const avg = new Array(frame1.descriptor.length);
    for (let i = 0; i < frame1.descriptor.length; i++) {
      const diff = frame1.descriptor[i] - frame2.descriptor[i];
      sumSq += diff * diff;
      avg[i] = (frame1.descriptor[i] + frame2.descriptor[i]) / 2;
    }
    const interFrameDist = Math.sqrt(sumSq);
    if (interFrameDist > 0.45) {
      throw new Error("Face moved too abruptly or changed between frames. Please hold steady and try again.");
    }
    return { embedding: avg, liveness_frames: 2 };
  }

  return {
    ensureModels,
    startCamera,
    stopCamera,
    captureEmbedding,
    drawOverlay,
  };
})();
