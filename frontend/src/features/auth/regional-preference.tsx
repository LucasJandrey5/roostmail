"use client";

import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslations } from "next-intl";
import { authRequest, leaveOnExpired } from "@/lib/api/auth";
import { isRegionalFormat, type RegionalFormat } from "@/lib/regional-format";
import type { components } from "@/lib/api/schema";

type Preferences = components["schemas"]["UserPreferences"];
type Preference = {
  format: RegionalFormat;
  loading: boolean;
  pending: boolean;
  error: "load" | "save" | null;
  reload: () => void;
  change: (value: RegionalFormat) => void;
};
const RegionalPreference = createContext<Preference | null>(null);

function readFormat(value: Preferences): RegionalFormat {
  if (!value || !isRegionalFormat(value.regional_format))
    throw new Error("Invalid regional preference response");
  return value.regional_format;
}

export function RegionalPreferenceProvider({
  userID,
  children,
}: {
  userID: string;
  children: ReactNode;
}) {
  const [format, setFormat] = useState<RegionalFormat>("en-US");
  const [loading, setLoading] = useState(true);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<Preference["error"]>(null);
  const [version, setVersion] = useState(0);
  const saving = useRef(false);
  const lifetime = useRef<AbortController | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    authRequest<Preferences>(
      "/auth/preferences",
      "GET",
      undefined,
      controller.signal,
    )
      .then((value) => {
        if (!controller.signal.aborted) setFormat(readFormat(value));
      })
      .catch((e) => {
        if (!controller.signal.aborted) {
          leaveOnExpired(e);
          setError("load");
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [userID, version]);

  async function change(next: RegionalFormat) {
    if (loading || saving.current || next === format) return;
    const controller = lifetime.current;
    if (!controller || controller.signal.aborted) return;
    const previous = format;
    saving.current = true;
    setPending(true);
    setError(null);
    setFormat(next);
    try {
      const result = await authRequest<Preferences>(
        "/auth/preferences",
        "PUT",
        { regional_format: next },
        controller.signal,
        undefined,
        userID,
      );
      if (!controller.signal.aborted) setFormat(readFormat(result));
    } catch (e) {
      if (!controller.signal.aborted) {
        leaveOnExpired(e);
        setFormat(previous);
        setError("save");
      }
    } finally {
      saving.current = false;
      if (!controller.signal.aborted) setPending(false);
    }
  }
  return (
    <RegionalPreference.Provider
      value={{
        format,
        loading,
        pending,
        error,
        change,
        reload() {
          setLoading(true);
          setError(null);
          setVersion((value) => value + 1);
        },
      }}
    >
      {children}
    </RegionalPreference.Provider>
  );
}

export function useRegionalPreference() {
  const preference = useContext(RegionalPreference);
  if (!preference)
    throw new Error("Regional preferences require an authenticated workspace");
  return preference;
}

export function RegionalFormatSelector() {
  const t = useTranslations("RegionalFormat");
  const { format, loading, pending, error, change, reload } =
    useRegionalPreference();
  return (
    <div className="regional-format">
      <label>
        <span>{t("label")}</span>
        <select
          value={format}
          disabled={loading || pending || error === "load"}
          aria-busy={loading || pending}
          onChange={(event) => {
            if (isRegionalFormat(event.target.value))
              change(event.target.value);
          }}
        >
          <option value="pt-BR">{t("brazil")}</option>
          <option value="en-US">{t("unitedStates")}</option>
        </select>
      </label>
      <p>{t("hint")}</p>
      {pending && <p role="status">{t("saving")}</p>}
      {error && (
        <p role="alert">
          {t(error === "load" ? "loadFailed" : "saveFailed")}
          {error === "load" && (
            <>
              {" "}
              <button type="button" onClick={reload}>
                {t("retry")}
              </button>
            </>
          )}
        </p>
      )}
    </div>
  );
}
