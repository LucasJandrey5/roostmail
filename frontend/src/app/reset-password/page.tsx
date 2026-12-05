import { AuthGate } from "@/features/auth/auth-gate";
export default function ResetPassword() {
  return <AuthGate mode="reset" />;
}
