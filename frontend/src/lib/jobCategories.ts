import {
  BarChart3, BriefcaseBusiness, Code2, Factory, GraduationCap, Handshake, HardHat, Headset, Landmark,
  Megaphone, Palette, Plane, RadioTower, Scale, ShoppingBag, Stethoscope, Truck, Users, UtensilsCrossed, Zap,
  type LucideIcon,
} from "lucide-react";

export interface JobCategory { key: string; query: string; icon: LucideIcon; matches: RegExp }

// Twenty job categories; counts come from title, category and company text.
export const jobCategories: JobCategory[] = [
  { key: "it", query: "разработ", icon: Code2, matches: /(разработ|программист|developer|backend|frontend|devops|\bqa\b|software|information technology|\bit\b)/i },
  { key: "sales", query: "продаж", icon: Handshake, matches: /(продаж|sales|менеджер по работе с клиентами)/i },
  { key: "marketing", query: "маркет", icon: Megaphone, matches: /(маркет|marketing|brand|smm|реклам)/i },
  { key: "finance", query: "финанс", icon: Landmark, matches: /(финанс|financ|бухгалт|accountant|аудит|audit|банк)/i },
  { key: "engineering", query: "инженер", icon: Factory, matches: /(инженер|engineer|производств|manufactur|технолог)/i },
  { key: "customerService", query: "обслужив", icon: Headset, matches: /(обслужив|support|customer|клиент|call.?center|оператор)/i },
  { key: "hr", query: "HR", icon: Users, matches: /(human resource|\bhr\b|персонал|рекрут|recruit|талант)/i },
  { key: "aviation", query: "Air Astana", icon: Plane, matches: /(air astana|pilot|пилот|cabin crew|бортпровод|aviation|авиа)/i },
  { key: "logistics", query: "логист", icon: Truck, matches: /(логист|logistic|склад|warehouse|водител|driver|курьер|courier|supply chain)/i },
  { key: "medicine", query: "врач", icon: Stethoscope, matches: /(врач|медиц|medical|doctor|nurse|медсестр|фармац|pharm)/i },
  { key: "education", query: "учитель", icon: GraduationCap, matches: /(учител|преподав|teacher|tutor|образован|education)/i },
  { key: "design", query: "дизайн", icon: Palette, matches: /(дизайн|design|ux|ui\b|иллюстр|креатив|creative)/i },
  { key: "construction", query: "строит", icon: HardHat, matches: /(строит|construction|прораб|архитект|architect|недвижим|real estate)/i },
  { key: "retail", query: "продав", icon: ShoppingBag, matches: /(продав|кассир|cashier|retail|розниц|магазин|merchandis)/i },
  { key: "hospitality", query: "повар", icon: UtensilsCrossed, matches: /(повар|cook|chef|официант|waiter|бариста|barista|гостиниц|hotel|ресторан)/i },
  { key: "legal", query: "юрист", icon: Scale, matches: /(юрист|юридич|lawyer|legal|адвокат|compliance)/i },
  { key: "management", query: "руководител", icon: BriefcaseBusiness, matches: /(руководител|директор|director|head of|manager|менеджер проект|консалт|consult)/i },
  { key: "analytics", query: "аналитик", icon: BarChart3, matches: /(аналит|analyst|analytics|data|данн)/i },
  { key: "energy", query: "нефт", icon: Zap, matches: /(нефт|газ|oil|gas|энерг|energy|горн|mining)/i },
  { key: "telecom", query: "телеком", icon: RadioTower, matches: /(телеком|telecom|сетев|network|связ|kcell|beeline|tele2)/i },
];

export const categoryByKey = (key: string) => jobCategories.find((item) => item.key === key);
