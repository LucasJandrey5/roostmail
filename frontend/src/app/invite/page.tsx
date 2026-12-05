import { AuthGate } from "@/features/auth/auth-gate";
export default function Invite() {
  return <AuthGate mode="invite" />;
}
