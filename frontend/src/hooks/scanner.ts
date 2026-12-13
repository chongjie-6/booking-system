import { useEffect, useEffectEvent, useRef, useState } from "react";

// A code out of view for this long counts as shown again, rather than the camera losing it for a moment.
const GONE_MS = 2000;

// Shows the back camera in the video given ref, and calls onCode with each QR code as it comes into view. error says
// why the camera can't be used, if it can't.
export function useScanner(onCode: (text: string) => void) {
  const ref = useRef<HTMLVideoElement>(null);
  const [error, setError] = useState("");
  const read = useEffectEvent(onCode);

  useEffect(() => {
    let gone = false;
    let stop = () => {};

    async function start() {
      // Loaded here, so only staff who scan download it.
      const { QRCanvas, frameLoop, rearCamera } = await import("qr/dom.js");
      if (gone || !ref.current) return;
      const camera = await rearCamera(ref.current);
      if (gone) return camera.stop();
      const canvas = new QRCanvas();
      let last = "";
      let seenAt = 0;
      const cancel = frameLoop(async () => {
        const text = await camera.readFrame(canvas, true);
        if (gone || typeof text !== "string") return;
        const now = Date.now();
        if (text !== last || now - seenAt > GONE_MS) read(text);
        last = text;
        seenAt = now;
      });
      stop = () => {
        cancel();
        camera.stop();
      };
    }

    start().catch((err) => {
      if (gone) return;
      setError(
        err instanceof DOMException && err.name === "NotAllowedError"
          ? "Allow the camera for this site in your browser's settings, or type the reference instead."
          : "Couldn't start the camera. Type the reference instead.",
      );
    });
    return () => {
      gone = true;
      stop();
    };
  }, []);

  return { ref, error };
}
