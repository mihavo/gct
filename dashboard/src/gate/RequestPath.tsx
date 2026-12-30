import type { ReactNode } from "react"
import { CheckIcon, HandlingIcon } from "@/gate/icons"
import type { Step, StepLook } from "@/gate/path"

const icons: Record<StepLook, ReactNode> = {
  neutral: null,
  passed: <CheckIcon />,
  stopped: <HandlingIcon handling="turned_away" />,
  testing: <HandlingIcon handling="testing" />,
  ready: <HandlingIcon handling="ready_to_test" />,
  "not reached": null,
}

const markColors: Record<StepLook, string> = {
  neutral: "border-control",
  passed: "border-healthy bg-healthy-soft text-healthy-text",
  stopped: "border-destructive bg-destructive text-white",
  testing: "border-unknown bg-unknown-soft text-unknown",
  ready: "border-unknown bg-unknown-soft text-unknown",
  "not reached": "border-control",
}

const lineColors: Record<StepLook, string> = {
  neutral: "border-control",
  passed: "border-healthy",
  stopped: "border-control",
  testing: "border-unknown",
  ready: "border-control",
  "not reached": "border-control",
}

const textColors: Record<StepLook, string> = {
  neutral: "",
  passed: "",
  stopped: "text-destructive-text",
  testing: "text-unknown",
  ready: "text-unknown",
  "not reached": "text-muted-foreground",
}

export function RequestPath({ steps, old }: { steps: Step[]; old: boolean }) {
  return (
    <dl className="-mx-1.5 flex">
      {steps.map(({ name, look, shown, spoken }, index) => (
        <div
          key={name}
          className={`relative flex min-w-0 flex-1 flex-col items-center px-0.5 text-center ${old ? "text-muted-foreground" : textColors[look]}`}
        >
          {index < steps.length - 1 && (
            <span
              aria-hidden="true"
              className={`absolute top-[15px] left-[calc(50%+20px)] w-[calc(100%-40px)] border-t-2 ${goesOn(look) ? "" : "border-dashed"} ${old ? "border-control" : lineColors[look]}`}
            />
          )}
          <span
            aria-hidden="true"
            className={`flex size-8 items-center justify-center border-[1.5px] ${look === "stopped" ? "rounded-[9px]" : "rounded-full"} ${look === "not reached" ? "border-dashed" : ""} ${old ? "border-control" : markColors[look]}`}
          >
            {icons[look]}
          </span>
          <dt className={`mt-2 ${look === "not reached" ? "" : "font-medium"}`}>
            {name}
          </dt>
          <dd
            title={shown}
            className={`relative min-h-[1.125rem] w-full truncate text-xs ${isCalm(look) ? "text-muted-foreground" : "font-medium"}`}
          >
            {shown}
            {spoken && (
              <span className="sr-only">
                {shown && ", "}
                {spoken}
              </span>
            )}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function goesOn(look: StepLook) {
  return look === "neutral" || look === "passed" || look === "testing"
}

function isCalm(look: StepLook) {
  return look === "neutral" || look === "passed" || look === "not reached"
}
