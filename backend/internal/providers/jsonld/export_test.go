package jsonld

import "jobhub-ai/backend/internal/providers/fetch"

func ParseRobotsForTest(s string) fetch.Robots { return fetch.ParseRobots([]byte(s)) }
