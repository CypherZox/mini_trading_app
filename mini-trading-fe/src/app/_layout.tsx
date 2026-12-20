import { Stack } from "expo-router";

import { ApplicationProvider } from "@/providers/application-provider";
import { createDeviceRuntime } from "@/runtime/create-device-runtime";

export default function RootLayout() {
  return (
    <ApplicationProvider createRuntime={createDeviceRuntime}>
      <Stack />
    </ApplicationProvider>
  );
}
