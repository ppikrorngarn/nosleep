import Foundation

enum SleepState: String, CaseIterable, Codable {
    case normal = "normal"
    case awake  = "awake"
    case unknown = "unknown"

    var displayName: String {
        switch self {
        case .awake:   return "AWAKE"
        case .normal:  return "SLEEP ALLOWED"
        case .unknown: return "UNKNOWN"
        }
    }

    var iconName: String {
        switch self {
        case .awake:   return "☕"
        case .normal:  return "😴"
        case .unknown: return "❓"
        }
    }

    var descriptionText: String {
        switch self {
        case .awake:   return "Your Mac will not sleep"
        case .normal:  return "Your Mac can sleep normally"
        case .unknown: return "Status unavailable, click Refresh"
        }
    }
}

struct StatusResponse: Codable {
    let ok: Bool
    // Absent in the failure object, which only carries ok and error.
    let state: String?
    let disablesleep: Int?
    let error: String?

    var parsedState: SleepState {
        return SleepState(rawValue: state ?? "") ?? .unknown
    }
}

struct ActionResponse: Codable {
    let ok: Bool
    let action: String?
    let user: String?
    let error: String?
}
