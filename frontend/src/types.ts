export type Profile = { id: string; character_id:number; name: string; grid_id: string; preferred_sets?: { set_id:string; priority:number }[]; main_weights?: Record<string,number>; sub_weights?: Record<string,number>; main_stats?:string[]; weights?:Record<string,number>; arc_fork_id?:string; team_allies?:TeamAlly[]; saved_goals?:Record<string,{target:number;label?:string;percent?:boolean;custom?:boolean;minimum?:number;maximum?:number;tolerance:number;strict_minimum?:boolean;disabled?:boolean}>; caps?: Record<string,{soft_cap:number;hard_cap:number;after_soft_scale:number}>; console_trait?: {area:number;property_id:string;value_per_module:number} }
export type SavedBuild = { character_id:number; profile_id:string; module_ids:string[]; cartridge_id?:string; arc_id?:string; stats?:Record<string,number>; updated_at:string }
export type WorkspaceCharacter = { character_id:number; name:string; level:number; breakthrough_level?:number; awaken_level:number; recorded_awakening_levels?:number[]; passive_references?:string[]; equipped_arc?:{name:string;level:number}; skills?:CharacterSkill[]; priority:number; build?:SavedBuild; team_gear?:{arc_id?:string;set_name?:string;set_pieces?:number;saved:boolean} }
export type BuildWorkspace = { characters:WorkspaceCharacter[] }
export type TargetGoal = { property_id: string; label: string; minimum: number; maximum?: number; percent: boolean }
export type TargetPreset = { name: string; goals: TargetGoal[] }
export type Cell = { x: number; y: number }
export type Placement = { module_id: string; cells: Cell[] }
export type Stat = { property_id: string; value: number; percent: boolean }
export type EquipmentScoreContribution = { source?:string; property_id:string; value:number; effective_value?:number; reference_value?:number; normalized_value?:number; weight:number; score:number; capped?:boolean }
export type OptimizedModule = {
  module: { local_id: string; level?: number; simulated_main_stat_level?: number; game_item_id?: string; geometry: string; main_stats: Stat[]; sub_stats: Stat[]; sub_stats_active: boolean; equipped_character_id?: number }
  breakdown: { total: number; contributions?: EquipmentScoreContribution[] }
  equipped_character_name?: string
}
export type StatSummary = { completeness: string; missing_sources: string[]; sources: Record<string, Record<string, number>>; derived: Record<string, number>; derived_conditional: Record<string, number>; derived_with_all_buffs?: Record<string, number> }
export type DamageResult = { instance_id:string; name:string; category:string; non_crit:number; crit:number; expected:number; total:number; factors:{coefficient:number;crit_rate:number;crit_damage:number;damage_zone:number;defense_zone:number;resistance_zone:number}; warnings?:string[] }
export type DamageGroup = { action_condition?: { exclusive_group: string; buff_id: string; buff_active: boolean }; buffed?: { build:number; current:number; build_crit:number; current_crit:number }; id:string;name:string;description:string;category:string;action_type?:string;build_damage:number;current_damage?:number;build_non_crit:number;current_non_crit?:number;build_crit:number;current_crit?:number;instances:number;max_stacks?:number;build_max_tick?:number;current_max_tick?:number;build_max_crit_tick?:number;current_max_crit_tick?:number }
export type DamageAnalysis = { status:string; enemy:{level:number;resistance:number;approximation?:string}; build:DamageResult[]; current?:DamageResult[]; groups?:DamageGroup[]; missing_inputs?:string[]; catalog_source:string }
export type GoalProgress = TargetGoal & { current: number; missing: number; progress: number; reached: boolean }
export type TeamAlly = { character_id: number; arc_id?: string }
export type Progression = { level: number; breakthrough: number }
export type ProgressionSimulation = { character?: Progression; arc?: Progression }
export type Result = {
  ally_buffs?: AllyBuffSummary[] | null
  buff_effects?: TeamPreview['conditional'] | null
  team_allies?: TeamAlly[]
  team_warnings?: string[]
  simulate_cartridge_main_stats?: boolean
  progression?: ProgressionSimulation
  optimization_mode: string
  profile_id: string
  grid: { width: number; height: number; playable: Cell[] }
  modules: OptimizedModule[]
  cartridge?: { level?:number; simulated_main_stat_level?:number; local_id: string; game_item_id: string; set_id: string; set_name: string; main_stats: Stat[]; sub_stats: Stat[]; equipped_character_id?:number }
  cartridge_breakdown?: { total: number; contributions?: EquipmentScoreContribution[] }
  stats: StatSummary
  current_stats?: StatSummary
  set: { id: string; name: string; required_geometries: string[] }
  target?: { name: string }
  goals?: GoalProgress[]
  current_goals?: GoalProgress[]
  conditional_goals?: GoalProgress[]
  current_conditional_goals?: GoalProgress[]
  character?: { characterId: number; name: string; level: number; breakthroughLevel: number; awakenLevel: number }
  weapon?: { forkId: string; name: string; level: number; breakthrough: number; star: number; equippedCharacterId?: number }
  excluded_equipped: number
  weapon_conditional_note?: string
  include_equipped: boolean
  cartridge_equipped_character_name?: string
  alternatives?: OptimizationAlternative[]
  damage?: DamageAnalysis
  solution: OptimizationSolution
}
export type OptimizationSolution = { ranking?: { score:number; equipment:number; tie_break?:number; objectives:number; structure:number; contributions?: {property_id:string; source?:string; input_property_id?:string; value:number; target:number; importance:number; points:number; score_scale?:number}[] }; score: number; module_score: number; set_bonus_score: number; cartridge_score: number; weapon_score?:number; selected_weapon_id?:string; selected_set_id?: string; set_matched_count?: number; complete: boolean; visited_states: number; placements: Placement[] }
export type OptimizationAlternative = { ally_buffs?: Result['ally_buffs']; buff_effects?: Result['buff_effects']; solution:OptimizationSolution; modules:OptimizedModule[]; weapon?:Result['weapon']; weapon_conditional_note?:string; cartridge?:Result['cartridge']; cartridge_breakdown?:Result['cartridge_breakdown']; stats:StatSummary; set:Result['set']; goals?:GoalProgress[]; conditional_goals?:GoalProgress[]; damage?:DamageAnalysis }
export type AllyBuffSummary = {id:string;character_id:number;character_name:string;ability_name?:string;property_id:string;percent:boolean;value?:number;duration_seconds?:number;condition:string;per_stack?:boolean;included:boolean;legacy_effect_id?:string}
export type SearchProgress = { visited: number; total?: number; elapsed_ms: number; candidates: number; workers?:number; pruned_branches?:number; finished?:boolean }
export type OptimizationLog = { started_at:string; finished_at?:string; status:string; entries:{level:string;stage:string;message:string}[] }
export type ScanLogEvent = { time:string; stage:string; status:string; version?:string; code?:string; counts?:Record<string,number> }
export type InventoryModule = { local_id:string; game_item_id?:string; quality:string; set_id:string; set_name:string; geometry:string; area:number; level:number; simulated_main_stat_level?:number; main_stats:Stat[]; sub_stats:Stat[]; sub_stats_active:boolean; locked?:boolean; equipped_character_id?:number; equipped_placement?:{row:number;column:number} }
export type InventoryCartridge = { local_id:string; game_item_id?:string; set_id:string; set_name:string; quality:string; level:number; main_stats:Stat[]; sub_stats:Stat[]; locked?:boolean; equipped_character_id?:number }
export type InventoryArc = { id:{solt:number;serial:number}; forkId:string; name:string; quality:string; level:number; breakthrough:number; star:number; equippedCharacterId?:number; equipped_character_name?:string; compatible_characters?:{character_id:number;name:string}[] }
export type InventoryResource = { id:{solt:number;serial:number}; itemId:string; name:string; quality?:string; quantity:number }
export type EquipmentCatalog = { modules:InventoryModule[]; cartridges:InventoryCartridge[]; arcs:InventoryArc[]; resources:InventoryResource[] }
export type ArcEffectParameter = { name_id: string; value: number; is_percent: boolean }
export type LocalizationCatalog = { locale:string; ui:Record<string,string>; stats:Record<string,string>; qualities:Record<string,string>; geometries:Record<string,string>; stat_sources:Record<string,string>; damage:Record<string,{name?:string;description?:string}>; abilities?:Record<string,string>; fork_effects?:Record<string,string>; fork_effect_parameters?:Record<string,ArcEffectParameter[]>; set_effects?:Record<string,string>; console_trait_effects?:Record<string,string>; furniture?:Record<string,string> }
export type CharacterSkill = { abilityId:string; category:string; level:number }
export type ObservedPanelStats = { maxHp?:number; attack?:number; defense?:number; endurance?:number; critRate?:number; critDamage?:number; chargeEfficiency?:number; cycleIntensity?:number; breakIntensity?:number; universalDamageBonus?:number; elementalDamageBonus?:number; panelBase?:{maxHp:number;attack:number;defense:number}; source?:string }
export type CurrentCharacter = { characterId:number; name:string; codename:string; level:number; breakthroughLevel:number; awakenLevel:number; recordedAwakeningLevels?:number[]; passiveReferences?:string[]; bondLevel?:number; skills?:CharacterSkill[]; stats?:ObservedPanelStats; observedAtLogin?:{activeEquipmentBuffs?:{equipmentId:number;buff:string;setId:string;setName:string;pieces:number;effect:string}[]} }
export type CharacterGameSnapshot = { character:CurrentCharacter; observed_panel_stats?:ObservedPanelStats; weapon?:InventoryArc; cartridges:InventoryCartridge[]; modules:InventoryModule[]; stats?:StatSummary; imported_at?:string }
export type AccountImportSummary = { has_import:boolean; imported_at?:string; source_generated_at?:string; characters:number; modules:number; cartridges:number; weapons:number; warnings?:string[] }
export type BuffCharacter = { character_id:number; name:string; bond_level?:number; bond_bonus_active:boolean; bond_stats:Stat[]|null }
export type AccountBuffPage = { furniture:{id:string;stats:Stat[];level?:number;progression_id?:string}[];detected_furniture_ids?:string[]; characters:BuffCharacter[]; puka_training?: {rank:number;stats?:Stat[]} }

export type SavedGoalSettings = {target:number;label?:string;percent?:boolean;custom?:boolean;minimum?:number;maximum?:number;tolerance:number;strict_minimum?:boolean;disabled?:boolean}
export type ProfileSettings = {main_stats:string[];weights:Record<string,number>;goals?:Record<string,SavedGoalSettings>;arc_fork_id?:string;simulate_cartridge_main_stats?:boolean;team_allies?:TeamAlly[]}
export type GoalTuning = {target:number;maximum:number;tolerance:number;importance:number;minimum?:number;strict_minimum?:boolean;custom?:boolean;label?:string;percent?:boolean}
export type UpdateInfo = {available:boolean;current_version:string;latest_version?:string;download_url?:string}
export type ArcConditionKey = { character_id: number; fork_id: string; trigger: string }
export type ArcConditionOption = ArcConditionKey & { arc_name: string; max_stacks: number }
export type ArcConditionSelection = ArcConditionKey & { stacks: number }
export type TeamPreview = {
  active_arc_progression?: Progression
  applied: { rule_id: string; source_ids: number[]; stat: Stat }[]
  conditional: { kind: 'skill' | 'arc' | 'set'; id: string; character_id: number; detail: string; trigger: string; star?: number; pieces?: number; source_ids?: number[]; non_stacking?: boolean; duration_seconds?: number; rotation_action?: string; bonus?: Stat; included?: boolean; projected_stats?: Stat[]; source_names?: string[]; equipment_name?: string; damage_tags?: string[]; damage_tags_any?: string[] }[]
  arc_conditions?: ArcConditionOption[]
}
