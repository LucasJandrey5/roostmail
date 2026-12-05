// Limit decorative image traffic without retaining private responses between mounts.
const waiting: { start: () => void }[] = [];
let running = 0;

function drain() {
  while (running < 4 && waiting.length) waiting.shift()!.start();
}

export function requestAvatar(
  src: string,
  signal: AbortSignal,
): Promise<Response> {
  return new Promise((resolve, reject) => {
    const job = {
      start: () => {
        signal.removeEventListener("abort", cancel);
        if (signal.aborted) {
          reject(signal.reason);
          return;
        }
        running++;
        // Keep the slot until the bounded body has been consumed by the caller.
        fetch(src, {
          signal,
          credentials: "same-origin",
          cache: "no-store",
          redirect: "error",
          referrerPolicy: "no-referrer",
        })
          .then(async (response) => {
            if (response.status !== 200) {
              resolve(response);
              return;
            }
            const body = await response.blob();
            if (body.size > 65536)
              throw new Error("Avatar exceeds image bound");
            resolve(
              new Response(body, {
                status: response.status,
                headers: response.headers,
              }),
            );
          }, reject)
          .catch(reject)
          .finally(() => {
            running--;
            drain();
          });
      },
    };
    const cancel = () => {
      const index = waiting.indexOf(job);
      if (index !== -1) waiting.splice(index, 1);
      reject(signal.reason);
    };
    if (signal.aborted) return reject(signal.reason);
    signal.addEventListener("abort", cancel, { once: true });
    waiting.push(job);
    drain();
  });
}
