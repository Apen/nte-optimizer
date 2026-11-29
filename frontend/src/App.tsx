import { TeamSelection, teamArcKey } from './components/team-selection'
import { ArcConditions, arcConditionKey } from './components/arc-conditions'
import { ResultView } from './components/build-results'
import { ProgressionInputs } from './components/progression-inputs'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Ban, CheckCircle2, CircleAlert, ChevronDown, LockKeyhole, Play, Square, X } from 'lucide-react'
import { AccountImportStatus, BuildWorkspace, CheckForUpdate, EquipmentCatalog, EquipBuildResult, LastOptimizationLog, Localization, OptimizeFlexibleSelection, PreviewTeam, Profiles, ResetProfileStrategy, SaveProfileSettings, SavedBuildResult, SetCharacterPriority, StopOptimization, Target } from '../wailsjs/go/main/DesktopApp'
import { AppSidebar, MobileNavigation, type Page } from './components/app-navigation'
import { SearchStatus, StatsEditor, normalizeGoalWeights, weightForGoal, weightKeyForGoal } from './components/optimizer-configuration'
import { OptimizationLogDialog } from './components/optimization-log-dialog'
import { UpdateDialog, type UpdateInfo } from './components/update-dialog'
import { Button } from './components/ui/button'
import { Card, CardContent } from './components/ui/card'
import { ImportPage } from './pages/import-page'
import { CharactersPage } from './pages/characters-page'
import { CharacterStatePage } from './pages/character-state-page'
import { AccountBuffsPage } from './pages/account-buffs-page'
import { savedBuildReservations } from './lib/build-reservations'
import { ArcsPage, CartridgesPage, ModulesPage, ResourcesPage } from './pages/inventory-pages'
import { errorMessage } from './lib/errors'
import { ProfileAutosave, RequestScope } from './lib/profile-autosave'
import { PresentationProvider } from './presentation'
import type { AccountImportSummary, ArcConditionOption, BuildWorkspace as Workspace, EquipmentCatalog as Catalog, InventoryArc, LocalizationCatalog, OptimizationLog, Profile, Progression, Result, SavedBuild, SearchProgress, TargetGoal, TargetPreset, TeamAlly } from './types'
import { applyLocalization, currentIntlLocale, initialLocale, setActiveLocale, t, type Locale } from './i18n'

const unavailableObjectiveProperties = new Set([
  'AtkBase', 'AtkUp', 'AtkAdd',
  'DefBase', 'DefUp', 'DefAdd',
  'HPMaxBase', 'HPMaxUp', 'HPMaxAdd', 'HPUp',
])
const noArcForkSelection = '__none__'

type ProfileDraft = [Record<string,number>,Record<string,number>,Record<string,number>,string[],string[],Record<string,number>,TargetGoal[],{main_stats:string[];weights:Record<string,number>},string,TeamAlly[]]

function displayGoal(goal:TargetGoal) { return goal.percent ? goal.minimum*100 : goal.minimum }

function validProgression(value?: Progression) {
  return !value || (Number.isSafeInteger(value.level) && value.level > 0 &&
    Number.isSafeInteger(value.breakthrough) && value.breakthrough >= 0)
}

export function App() {
  const [profiles,setProfiles]=useState<Profile[]>([])
  const [workspace,setWorkspace]=useState<Workspace>({characters:[]})
  const [catalog,setCatalog]=useState<Catalog>({modules:[],cartridges:[],arcs:[],resources:[]})
  const [catalogLoaded,setCatalogLoaded]=useState(false)
  const [selectedCharacter,setSelectedCharacter]=useState(0)
  const [savedTeamAllies,setTeamAllies]=useState<TeamAlly[]>([])
  const [profile,setProfile]=useState('')
  const [searchMode,setSearchMode]=useState<'fast'|'beta'>('fast')
  const [locale,setLocale]=useState<Locale>(()=>initialLocale(localStorage.getItem('nte-optimizer-locale')))
  const [presentation,setPresentation]=useState<LocalizationCatalog>({locale,ui:{},stats:{},qualities:{},geometries:{},stat_sources:{},damage:{},abilities:{}})
  const [preset,setPreset]=useState<TargetPreset>()
  const [customGoals,setCustomGoals]=useState<TargetGoal[]>([])
  const [goals,setGoals]=useState<Record<string,number>>({})
	const [maximums,setMaximums]=useState<Record<string,number>>({})
  const [tolerances,setTolerances]=useState<Record<string,number>>({})
  const [strictMinimums,setStrictMinimums]=useState<Record<string,number>>({})
  const [disabledGoals,setDisabledGoals]=useState<string[]>([])
  const [strictGoals,setStrictGoals]=useState<string[]>([])
  const [weightEdits,setWeightEdits]=useState<Record<string,{main_stats:string[];weights:Record<string,number>}>>({})
  const [running,setRunning]=useState(false)
  const [stopping,setStopping]=useState(false)
  const [progress,setProgress]=useState<SearchProgress>()
  const [result,setResult]=useState<Result>()
  const [savedBuildSelection,setSavedBuildSelection]=useState<SavedBuild>()
  const [settingsOpen,setSettingsOpen]=useState(true)
  const [pinnedModules,setPinnedModules]=useState<string[]>([])
  const [excludeEquipped,setExcludeEquipped]=useState(false)
  const [simulateModuleStats, setSimulateModuleStats] = useState(false)
  const [characterProgressionDraft, setCharacterProgressionDraft] = useState<{ profile: string; value: Progression }>()
  const [arcProgressionDraft, setArcProgressionDraft] = useState<{ scope: string; value: Progression }>()
  const reservations = useMemo(() => savedBuildReservations(workspace.characters), [workspace.characters])
  const [excludedModules,setExcludedModules]=useState<string[]>([])
  const [page,setPage]=useState<Page>('characters')
  const [importSummary,setImportSummary]=useState<AccountImportSummary>({has_import:false,characters:0,modules:0,cartridges:0,weapons:0})
  const [saveToast,setSaveToast]=useState<{message:string;error:boolean}>()
  const [optimizationLog,setOptimizationLog]=useState<OptimizationLog>()
  const [optimizationError,setOptimizationError]=useState('')
  const [update,setUpdate]=useState<UpdateInfo>()
  const toastTimer=useRef<ReturnType<typeof setTimeout>|undefined>(undefined)
  const autosave=useRef(new ProfileAutosave()).current
  const requests=useRef(new RequestScope()).current
  const profileDrafts=useRef(new Map<string,ProfileDraft>())
  const [loadedProfile,setLoadedProfile]=useState('')
  const [profileReload,setProfileReload]=useState(0)
  const settingsSaveQueue=useRef<Promise<void>>(Promise.resolve())
  const selectionTouched=useRef(false)
  const teamAllies=useMemo(()=>savedTeamAllies.filter(ally=>ally.character_id!==selectedCharacter&&workspace.characters.some(character=>character.character_id===ally.character_id)),[savedTeamAllies,selectedCharacter,workspace.characters])
  const selectedProfile=useMemo(()=>profiles.find(item=>item.id===profile),[profiles,profile])
  const weights=useMemo(()=>normalizeGoalWeights(weightEdits[profile]||{main_stats:selectedProfile?.main_stats||Object.keys(selectedProfile?.main_weights||{}),weights:selectedProfile?.weights||selectedProfile?.sub_weights||{}}),[weightEdits,profile,selectedProfile])
  const goalDefinitions=useMemo(()=>[...(preset?.goals||[]),...customGoals],[preset,customGoals])
  const importances=useMemo(()=>Object.fromEntries(goalDefinitions.map(goal=>[goal.property_id,weightForGoal(goal.property_id,weights)])),[goalDefinitions,weights])
  const compatibleProfiles=useMemo(()=>profiles.filter(item=>item.character_id===selectedCharacter),[profiles,selectedCharacter])
  const compatibleArcs=useMemo(()=>{
    const byFork=new Map<string,InventoryArc>()
    for(const arc of catalog.arcs){
      if(!arc.compatible_characters?.some(character=>character.character_id===selectedCharacter))continue
      if(teamAllies.some(ally=>workspace.characters.find(character=>character.character_id===ally.character_id)?.team_gear?.arc_id===teamArcKey(arc)))continue
      const current=byFork.get(arc.forkId)
      if(!current||betterArcCopy(arc,current))byFork.set(arc.forkId,arc)
    }
    return Array.from(byFork.values()).sort((a,b)=>b.level-a.level||(a.name||a.forkId).localeCompare(b.name||b.forkId,currentIntlLocale()))
  },[catalog.arcs,selectedCharacter,teamAllies,workspace.characters])
  const savedArcForkID=selectedProfile?.arc_fork_id||''
  const selectedArcForkID=savedArcForkID===noArcForkSelection||compatibleArcs.some(arc=>arc.forkId===savedArcForkID)?savedArcForkID:catalogLoaded&&compatibleArcs.length===0?noArcForkSelection:''
  const scannedCharacter = workspace.characters.find(character => character.character_id === selectedCharacter)
  const selectedArc = compatibleArcs.find(arc => arc.forkId === selectedArcForkID)
  const characterProgression = characterProgressionDraft?.profile === profile ? characterProgressionDraft.value : undefined
  const arcConditionScope = JSON.stringify([profile, selectedArcForkID, teamAllies.map(ally =>
    [ally.character_id, workspace.characters.find(character => character.character_id === ally.character_id)?.team_gear?.arc_id],
  )])
  const [arcPreview, setArcPreview] = useState<{ scope: string; options: ArcConditionOption[]; activeArcProgression?: Progression; failed?: boolean }>()
  const scannedArcProgression = selectedArc && arcPreview?.scope === arcConditionScope ? arcPreview.activeArcProgression : undefined
  const arcProgression = scannedArcProgression && arcProgressionDraft?.scope === arcConditionScope ? arcProgressionDraft.value : undefined
  const progressionValid = validProgression(characterProgression) && validProgression(arcProgression)
  const [arcSelection, setArcSelection] = useState<{ scope: string; stacks: Record<string, number> }>()
  const arcOptions = arcPreview?.scope === arcConditionScope ? arcPreview.options : []
  const confirmedArcStacks = arcSelection?.scope === arcConditionScope ? arcSelection.stacks : {}
  useEffect(() => {
    if (page !== 'builds' || !profile || !catalogLoaded || loadedProfile !== profile) return
    let active = true
    PreviewTeam(profile, locale, selectedArcForkID, teamAllies).then(preview => {
      if (active) setArcPreview({ scope: arcConditionScope, options: preview.arc_conditions ?? [], activeArcProgression: preview.active_arc_progression })
    }).catch(error => {
      if (!active) return
      setArcPreview({ scope: arcConditionScope, options: [], failed: true })
      console.error('Failed to load Arc conditions', error)
    })
    return () => { active = false }
  }, [arcConditionScope, catalogLoaded, loadedProfile, locale, page, profile, selectedArcForkID, teamAllies])
  const availableMainStats=useMemo(()=>Array.from(new Set(catalog.cartridges.flatMap(item=>item.main_stats.map(stat=>stat.property_id)))),[catalog.cartridges])
  const availableGoalDefinitions=useMemo(()=>{
    const observedUnits=new Map<string,boolean>()
    const equipmentStats=[...catalog.modules,...catalog.cartridges].flatMap(item=>[...item.main_stats,...item.sub_stats])
    for(const stat of equipmentStats)if(!observedUnits.has(stat.property_id))observedUnits.set(stat.property_id,stat.percent)
    const known=new Map(goalDefinitions.map(goal=>[goal.property_id,goal]))
    const propertyIDs=new Set([...Object.keys(presentation.stats),...known.keys()])
    return Array.from(propertyIDs).filter(propertyID=>!unavailableObjectiveProperties.has(propertyID)).map(propertyID=>{
      const existing=known.get(propertyID)
      const label=presentation.stats[propertyID]||existing?.label||propertyID
      return {property_id:propertyID,label,minimum:existing?.minimum||0,percent:existing?.percent??observedUnits.get(propertyID)??label.trim().endsWith('%')}
    })
  },[catalog.modules,catalog.cartridges,goalDefinitions,presentation.stats])
  const changeWeight=(id:string,value:number)=>{const nextWeights={...weights,weights:{...weights.weights,[id]:value}};setWeightEdits(current=>({...current,[profile]:nextWeights}));scheduleSettingsSave(goals,maximums,tolerances,disabledGoals,strictGoals,strictMinimums,goalDefinitions,nextWeights)}
  const changeMainStats=(main_stats:string[])=>{const nextWeights={...weights,main_stats};setWeightEdits(current=>({...current,[profile]:nextWeights}));scheduleSettingsSave(goals,maximums,tolerances,disabledGoals,strictGoals,strictMinimums,goalDefinitions,nextWeights)}
  const showSaveToast=(message:string,error=false)=>{if(toastTimer.current)clearTimeout(toastTimer.current);setSaveToast({message,error});toastTimer.current=setTimeout(()=>setSaveToast(undefined),3500)}
  const persistSettings=async(nextGoals=goals,nextMaximums=maximums,nextTolerances=tolerances,nextDisabled=disabledGoals,nextStrict=strictGoals,nextMinimums=strictMinimums,nextDefinitions=goalDefinitions,nextWeights=weights,nextArcForkID=selectedArcForkID,nextTeamAllies=teamAllies)=>{
    autosave.cancel(profile)
    if(!profile)return false
    try{
      const profileID=profile
      const version=autosave.version(profileID)
      profileDrafts.current.set(profileID,[nextGoals,nextMaximums,nextTolerances,nextDisabled,nextStrict,nextMinimums,nextDefinitions,nextWeights,nextArcForkID,nextTeamAllies])
      const profileName=selectedProfile?.name||profileID
      const baseGoalIDs=new Set((preset?.goals||[]).map(goal=>goal.property_id))
      const savedGoals=Object.fromEntries(nextDefinitions.map(goal=>{
        const custom=!baseGoalIDs.has(goal.property_id)
        const settings={target:(nextGoals[goal.property_id]||0)/(goal.percent?100:1),maximum:(nextMaximums[goal.property_id]||0)/(goal.percent?100:1),minimum:nextStrict.includes(goal.property_id)?(nextMinimums[goal.property_id]||0)/(goal.percent?100:1):undefined,tolerance:(nextTolerances[goal.property_id]||0)/100,strict_minimum:nextStrict.includes(goal.property_id),disabled:nextDisabled.includes(goal.property_id),...(custom?{label:presentation.stats[goal.property_id]||goal.label,percent:goal.percent,custom:true}:{})}
        return [goal.property_id,settings]
      }))
      const settings={...nextWeights,arc_fork_id:nextArcForkID,team_allies:nextTeamAllies,goals:savedGoals}
      const save=settingsSaveQueue.current.catch(()=>undefined).then(async()=>{
        await SaveProfileSettings(profileID,settings)
        if(autosave.version(profileID)!==version)return
        setProfiles(items=>items.map(item=>item.id===profileID?{...item,main_stats:nextWeights.main_stats,weights:nextWeights.weights,arc_fork_id:nextArcForkID,team_allies:nextTeamAllies,saved_goals:savedGoals}:item))
        showSaveToast(t('profile_saved',{name:profileName}))
      })
      settingsSaveQueue.current=save.then(()=>undefined,()=>undefined)
      await save
      return true
    }catch(error){console.error('Failed to save profile settings',error);showSaveToast(t('profile_save_failed',{name:selectedProfile?.name||profile}),true);return false}
  }
  const scheduleSettingsSave=(...snapshot:Parameters<typeof persistSettings>)=>{
    setOptimizationError('')
    const draft:ProfileDraft=[snapshot[0]??goals,snapshot[1]??maximums,snapshot[2]??tolerances,snapshot[3]??disabledGoals,snapshot[4]??strictGoals,snapshot[5]??strictMinimums,snapshot[6]??goalDefinitions,snapshot[7]??weights,snapshot[8]??(selectedArcForkID),snapshot[9]??teamAllies]
    profileDrafts.current.set(profile,draft)
    autosave.schedule(profile,()=>persistSettings(...draft))
  }
  const changeTeam=(allies:TeamAlly[])=>{
    requests.invalidate()
    setTeamAllies(allies)
    setResult(undefined)
    setSavedBuildSelection(undefined)
    void persistSettings(goals,maximums,tolerances,disabledGoals,strictGoals,strictMinimums,goalDefinitions,weights,selectedArcForkID,allies)
  }
  const changeArc=(arcForkID:string)=>{
    autosave.cancel(profile)
    setArcProgressionDraft(undefined)
    setProfiles(items=>items.map(item=>item.id===profile?{...item,arc_fork_id:arcForkID}:item))
    setResult(undefined)
    void persistSettings(goals,maximums,tolerances,disabledGoals,strictGoals,strictMinimums,goalDefinitions,weights,arcForkID)
  }
  const saveSettings=async()=>{await persistSettings()}
  const removeGoal=(id:string)=>{const next=disabledGoals.includes(id)?disabledGoals:[...disabledGoals,id];setDisabledGoals(next);void persistSettings(goals,maximums,tolerances,next)}
  const restoreGoal=(id:string)=>{const next=disabledGoals.filter(item=>item!==id);setDisabledGoals(next);void persistSettings(goals,maximums,tolerances,next)}
  const addGoal=(goal:TargetGoal)=>{
    if(goalDefinitions.some(item=>item.property_id===goal.property_id)){restoreGoal(goal.property_id);return}
    const nextCustomGoals=[...customGoals,goal]
    const nextDefinitions=[...(preset?.goals||[]),...nextCustomGoals]
    const nextGoals={...goals,[goal.property_id]:0}
    const nextMaximums={...maximums,[goal.property_id]:0}
    const nextTolerances={...tolerances,[goal.property_id]:5}
    const weightKey=weightKeyForGoal(goal.property_id,weights)
    const nextWeights={...weights,weights:{...weights.weights,[weightKey]:weightForGoal(goal.property_id,weights)||1}}
    setCustomGoals(nextCustomGoals)
    setGoals(nextGoals)
    setMaximums(nextMaximums)
    setTolerances(nextTolerances)
    setWeightEdits(current=>({...current,[profile]:nextWeights}))
    void persistSettings(nextGoals,nextMaximums,nextTolerances,disabledGoals,strictGoals,strictMinimums,nextDefinitions,nextWeights)
  }
  const changeGoal=(id:string,value:number)=>{const nextGoals={...goals,[id]:value};setGoals(nextGoals);scheduleSettingsSave(nextGoals)}
  const changeMaximum=(id:string,value:number)=>{const nextMaximums={...maximums,[id]:value};setMaximums(nextMaximums);scheduleSettingsSave(goals,nextMaximums)}
  const changeMinimum=(id:string,value:number)=>{const nextMinimums={...strictMinimums,[id]:value},nextStrict=value>0?(strictGoals.includes(id)?strictGoals:[...strictGoals,id]):strictGoals.filter(item=>item!==id);setStrictMinimums(nextMinimums);setStrictGoals(nextStrict);scheduleSettingsSave(goals,maximums,tolerances,disabledGoals,nextStrict,nextMinimums)}
  const resetWeights=async()=>{autosave.cancel(profile);try{await settingsSaveQueue.current;profileDrafts.current.delete(profile);await ResetProfileStrategy(profile);const refreshed=await Profiles();setProfiles(refreshed);setWeightEdits(current=>{const next={...current};delete next[profile];return next});setProfileReload(value=>value+1)}catch(error){console.error('Failed to reset profile strategy',error)}}

  useEffect(() => { Profiles().then((items:Profile[]) => { setProfiles(items) }).catch(error=>console.error('Failed to load profiles',error)) },[])
  useEffect(() => { let active=true;BuildWorkspace(locale).then((value:Workspace)=>{if(active)setWorkspace(value)}).catch(error=>{if(active)console.error('Failed to load build workspace',error)});return()=>{active=false} },[locale])
  useEffect(() => { if(selectionTouched.current&&selectedCharacter)return;const next=workspace.characters.find(character=>profiles.some(item=>item.character_id===character.character_id))?.character_id||workspace.characters[0]?.character_id||0;if(next)setSelectedCharacter(next) },[workspace.characters,profiles,selectedCharacter])
  useEffect(() => { let active=true;EquipmentCatalog(locale).then((value:Catalog)=>{if(active){setCatalog(value);setCatalogLoaded(true)}}).catch(error=>{if(active)console.error('Failed to load equipment catalog',error)});return()=>{active=false} },[locale])
  useEffect(() => { AccountImportStatus().then((value:AccountImportSummary)=>setImportSummary(value)).catch(error=>console.error('Failed to load account import status',error)) },[])
  useEffect(() => { CheckForUpdate().then((value:UpdateInfo)=>{if(value.available)setUpdate(value)}).catch(()=>{}) },[])
  useEffect(() => { let active=true;requests.invalidate();setResult(undefined);setRunning(false);void StopOptimization();setActiveLocale(locale);localStorage.setItem('nte-optimizer-locale',locale);Localization(locale).then((value:LocalizationCatalog)=>{if(!active)return;applyLocalization(locale,value);setPresentation(value)}).catch(error=>{if(active)console.error('Failed to load localization',error)});return()=>{active=false} },[locale])
  useEffect(() => { const matches=profiles.filter(item=>item.character_id===selectedCharacter); setProfile(current=>matches.some(item=>item.id===current)?current:(matches[0]?.id||'')) },[selectedCharacter,profiles])
  useEffect(() => {
    requests.invalidate();setRunning(false);setStopping(false);setLoadedProfile('');setTeamAllies([]);void StopOptimization()
    if(!profile){setPreset(undefined);setCustomGoals([]);setGoals({});setMaximums({});setDisabledGoals([]);setStrictGoals([]);setStrictMinimums({});return}
    let active=true
    Target(profile).then((value:TargetPreset)=>{
      if(!active)return
      const saved=profiles.find(item=>item.id===profile)
      const baseIDs=new Set(value.goals.map(goal=>goal.property_id))
      const savedCustomGoals:TargetGoal[]=Object.entries(saved?.saved_goals||{}).filter(([id,settings])=>settings.custom&&!baseIDs.has(id)).map(([id,settings])=>({property_id:id,label:settings.label||id,minimum:settings.target,percent:!!settings.percent}))
      const draft=profileDrafts.current.get(profile)
      setTeamAllies(draft?.[9]??saved?.team_allies??[])
      if(draft){setPreset(value);setCustomGoals(draft[6].filter(goal=>!baseIDs.has(goal.property_id)));setGoals(draft[0]);setMaximums(draft[1]);setTolerances(draft[2]);setDisabledGoals(draft[3]);setStrictGoals(draft[4]);setStrictMinimums(draft[5]);setLoadedProfile(profile);return}
      setLoadedProfile(profile)
      const definitions=[...value.goals,...savedCustomGoals]
      setPreset(value)
      setCustomGoals(savedCustomGoals)
      setGoals(Object.fromEntries(definitions.map(goal=>[goal.property_id,saved?.saved_goals?.[goal.property_id]?.target!=null?saved.saved_goals[goal.property_id].target*(goal.percent?100:1):displayGoal(goal)])))
      setMaximums(Object.fromEntries(definitions.map(goal=>[goal.property_id,saved?.saved_goals?.[goal.property_id]?.maximum!=null?(saved.saved_goals[goal.property_id].maximum||0)*(goal.percent?100:1):goal.maximum!=null?(goal.percent?goal.maximum*100:goal.maximum):0])))
      setTolerances(Object.fromEntries(definitions.map(goal=>[goal.property_id,saved?.saved_goals?.[goal.property_id]?.tolerance!=null?saved.saved_goals[goal.property_id].tolerance*100:5])))
      setDisabledGoals(definitions.filter(goal=>saved?.saved_goals?.[goal.property_id]?.disabled).map(goal=>goal.property_id))
      setStrictGoals(definitions.filter(goal=>saved?.saved_goals?.[goal.property_id]?.strict_minimum).map(goal=>goal.property_id))
      setStrictMinimums(Object.fromEntries(definitions.map(goal=>{const entry=saved?.saved_goals?.[goal.property_id];const amount=entry?.minimum??(entry?.strict_minimum?(entry.target*(1-(entry.tolerance||0))):0);return [goal.property_id,amount*(goal.percent?100:1)]})))
    }).catch(error=>{if(active)console.error('Failed to load target profile',error)})
    return()=>{active=false}
  },[profile,profileReload])
  useEffect(() => { setResult(undefined) }, [profile, goals, maximums, tolerances, disabledGoals, strictGoals, strictMinimums, weights, goalDefinitions, pinnedModules, excludedModules, excludeEquipped, simulateModuleStats, characterProgression, arcProgression])
  useEffect(() => { setSettingsOpen(!result) }, [result])
  useEffect(() => window.runtime.EventsOn('optimizer:progress',(value:SearchProgress)=>setProgress(value)),[])
  useEffect(()=>()=>{if(toastTimer.current)clearTimeout(toastTimer.current);void autosave.flushAll()},[])

  async function optimize() {
    if (!progressionValid) return
    const ticket=requests.begin()
    setRunning(true); setStopping(false); setResult(undefined); setSavedBuildSelection(undefined); setOptimizationError(''); setOptimizationLog(undefined); setProgress({visited:0,total:0,elapsed_ms:0,candidates:0,workers:0})
    try {
      if(!await persistSettings()||!requests.current(ticket))return
      const baseGoalIDs=new Set((preset?.goals||[]).map(goal=>goal.property_id))
      const tuned=Object.fromEntries(goalDefinitions.filter(goal=>!disabledGoals.includes(goal.property_id)).map(goal=>[goal.property_id,{target:(goals[goal.property_id]||0)/(goal.percent?100:1),maximum:(maximums[goal.property_id]||0)/(goal.percent?100:1),tolerance:(tolerances[goal.property_id]||0)/100,importance:importances[goal.property_id]??1,minimum:strictGoals.includes(goal.property_id)?(strictMinimums[goal.property_id]||0)/(goal.percent?100:1):0,strict_minimum:strictGoals.includes(goal.property_id),...(baseGoalIDs.has(goal.property_id)?{}:{custom:true,label:presentation.stats[goal.property_id]||goal.label,percent:goal.percent})}]))
      const arcConditions = arcOptions.flatMap(option => {
        const stacks = confirmedArcStacks[arcConditionKey(option)]
        return stacks ? [{ character_id: option.character_id, fork_id: option.fork_id, trigger: option.trigger, stacks }] : []
      })
      const progression = {
        ...(characterProgression ? { character: characterProgression } : {}),
        ...(arcProgression ? { arc: arcProgression } : {}),
      }
      const value=await OptimizeFlexibleSelection(profile,false,locale,searchMode,tuned,pinnedModules,excludedModules,{...weights,simulate_cartridge_main_stats:true,simulate_module_stats:simulateModuleStats,team_allies:teamAllies,exclude_equipped:excludeEquipped,...(characterProgression || arcProgression ? { progression } : {}),...(arcConditions.length ? {arc_conditions:arcConditions} : {})},selectedArcForkID)
      if(requests.current(ticket))setResult(value)
    } catch(error) { if(!requests.current(ticket))return;setOptimizationError(errorMessage(error));setSettingsOpen(true);console.error('Optimization failed',error) } finally { if(requests.current(ticket)){try{const log=await LastOptimizationLog();if(requests.current(ticket))setOptimizationLog(log)}catch(error){console.error('Failed to load optimization log',error)}if(requests.current(ticket)){setRunning(false);setStopping(false)}} }
  }
  async function stop() { setStopping(true); await StopOptimization() }
  async function saveCharacterOrder(ids:number[]) { try{setWorkspace(await SetCharacterPriority(ids,locale))}catch(error){console.error('Failed to save character order',error)} }
  async function moveCharacter(characterID:number,direction:-1|1) { const ids=workspace.characters.map(character=>character.character_id),index=ids.indexOf(characterID),target=index+direction;if(index<0||target<0||target>=ids.length)return;[ids[index],ids[target]]=[ids[target],ids[index]];await saveCharacterOrder(ids) }
  async function saveResult(build: Result) {
    setWorkspace(await EquipBuildResult(build, locale))
  }
  function openCharacterBuild(id:number) { selectCharacter(id);setPage('builds');const character=workspace.characters.find(item=>item.character_id===id);setSavedBuildSelection(character?.build);if(character?.build)setProfile(character.build.profile_id) }
  useEffect(()=>{
    if(!savedBuildSelection||loadedProfile!==profile||savedBuildSelection.character_id!==selectedCharacter)return
    let active=true
    const ticket=requests.begin()
    SavedBuildResult(selectedCharacter).then(value=>{if(active&&requests.current(ticket))setResult(value)}).catch(error=>{if(active&&requests.current(ticket)){setSavedBuildSelection(undefined);console.error('Failed to load saved build',error)}})
    return()=>{active=false}
  },[savedBuildSelection,loadedProfile,profile,selectedCharacter])
  async function refreshImportedData(summary:AccountImportSummary) { requests.invalidate();void StopOptimization();setRunning(false); const [nextWorkspace,nextCatalog]=await Promise.all([BuildWorkspace(locale),EquipmentCatalog(locale)]);setWorkspace(nextWorkspace);setCatalog(nextCatalog);setCatalogLoaded(true);setImportSummary(summary);setResult(undefined);setSavedBuildSelection(undefined);setCharacterProgressionDraft(undefined);setArcProgressionDraft(undefined) }

  const togglePinned=(id:string)=>{setExcludedModules(items=>items.filter(item=>item!==id));setPinnedModules(items=>items.includes(id)?items.filter(item=>item!==id):[...items,id])}
  const toggleExcluded=(id:string)=>{setPinnedModules(items=>items.filter(item=>item!==id));setExcludedModules(items=>items.includes(id)?items.filter(item=>item!==id):[...items,id])}
  const selectCharacter=(id:number)=>{requests.invalidate();void StopOptimization();setRunning(false);setStopping(false);void autosave.flushAll();selectionTouched.current=true;setSelectedCharacter(id);setResult(undefined);setSavedBuildSelection(undefined);setPinnedModules([]);setExcludedModules([]);setCharacterProgressionDraft(undefined);setArcProgressionDraft(undefined)}
  return <PresentationProvider catalog={presentation}><div className="app-shell">{update&&<UpdateDialog update={update} onClose={()=>setUpdate(undefined)}/>}<AppSidebar page={page} onPage={setPage} characters={workspace.characters} catalog={catalog} importSummary={importSummary} locale={locale} onLocaleChange={setLocale}/><main className="app-main">
    <MobileNavigation page={page} onPage={setPage} locale={locale} onLocaleChange={setLocale}/>
    {page==='characters'?<CharactersPage characters={workspace.characters} selected={selectedCharacter} onSelect={selectCharacter} onMove={moveCharacter} onReorder={ids=>void saveCharacterOrder(ids)} onBuild={openCharacterBuild} onState={id=>{selectCharacter(id);setPage('character-state')}}/>:page==='character-state'?<CharacterStatePage characterID={selectedCharacter} locale={locale} onBack={()=>setPage('characters')}/>:page==='account-buffs'?<AccountBuffsPage locale={locale}/>:page==='cartridges'?<CartridgesPage items={catalog.cartridges} characters={workspace.characters} reservations={reservations.cartridges}/>:page==='modules'?<ModulesPage items={catalog.modules} characters={workspace.characters} reservations={reservations.modules}/>:page==='arcs'?<ArcsPage items={catalog.arcs}/>:page==='resources'?<ResourcesPage items={catalog.resources}/>:page==='import'?<ImportPage summary={importSummary} locale={locale} onImported={refreshImportedData}/>:<>
     <details className="settings-disclosure" open={settingsOpen} onToggle={event=>setSettingsOpen(event.currentTarget.open)}>
     <summary aria-expanded={settingsOpen}>
       <span className="settings-disclosure-context">
         <strong>{t('configuration')}</strong>
         <span>{workspace.characters.find(character=>character.character_id===selectedCharacter)?.name || t('nav_characters')} · {compatibleProfiles.find(item=>item.id===profile)?.name || t('profile')} · {t(searchMode==='fast'?'search_fast':'search_beta')}</span>
       </span>
       <span className="settings-disclosure-action"><span>{settingsOpen?t('collapse_settings'):t('edit_settings')}</span><ChevronDown aria-hidden="true" className="size-4" /></span>
     </summary>
     <fieldset disabled={running||loadedProfile!==profile} className="configuration-panel mb-3">
      <div className="strategy-field">{workspace.characters.find(character=>character.character_id===selectedCharacter)&&<img className="strategy-character-image" src={`/game_ui/characters/${selectedCharacter}.png`} alt=""/>}<Field label={t('profile')}><select disabled={!compatibleProfiles.length} value={profile} onChange={e=>{setSavedBuildSelection(undefined);setProfile(e.target.value)}}>{compatibleProfiles.length?compatibleProfiles.map(item=><option key={item.id} value={item.id}>{item.name||item.id}</option>):<option>{t('no_profile')}</option>}</select></Field><Field label={t('arc')}><select disabled={!profile||!catalogLoaded} value={selectedArcForkID} onChange={event=>changeArc(event.target.value)}><option value="" disabled>{t('select_arc')}</option>{compatibleArcs.map(arc=><option key={arc.forkId} value={arc.forkId}>{arc.name||arc.forkId} · {t('level')} {arc.forkId === selectedArcForkID ? scannedArcProgression?.level ?? arc.level : arc.level}</option>)}<option value={noArcForkSelection}>{t('no_arc')}</option></select></Field><Field label={t('search_method')}><select value={searchMode} onChange={event=>{setSearchMode(event.target.value as 'fast'|'beta');setResult(undefined)}}><option value="fast">{t('search_fast')}</option><option value="beta">{t('search_beta')}</option></select></Field><Button className="strategy-search-button" disabled={!profile||!selectedArcForkID||!progressionValid} onClick={optimize}><Play className="mr-2 size-4"/>{t('find_best_build')}</Button></div>
      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        {scannedCharacter && scannedCharacter.breakthrough_level !== undefined &&
          <ProgressionInputs label={t('character_progression')} scanned={{ level: scannedCharacter.level, breakthrough: scannedCharacter.breakthrough_level }}
            value={characterProgression} onChange={value => setCharacterProgressionDraft(value ? { profile, value } : undefined)} />}
        {scannedArcProgression &&
          <ProgressionInputs label={t('arc_progression')} scanned={scannedArcProgression}
            value={arcProgression} onChange={value => setArcProgressionDraft(value ? { scope: arcConditionScope, value } : undefined)} />}
      </div>
      <label className="mt-3 flex items-center gap-2 text-sm text-slate-300">
        <input type="checkbox" checked={simulateModuleStats} onChange={event => setSimulateModuleStats(event.target.checked)} />
        {t('simulate_module_stats')}
      </label>
      <TeamSelection activeID={selectedCharacter} characters={workspace.characters} arcs={catalog.arcs} allies={teamAllies} onChange={changeTeam}>
        {arcPreview?.scope === arcConditionScope && arcPreview.failed && <p className="mt-2 text-sm text-amber-200" role="status">{t('team_preview_failed')}</p>}
        <ArcConditions options={arcOptions} selected={confirmedArcStacks} characters={workspace.characters} onChange={(key, stacks) => {
          setArcSelection({ scope: arcConditionScope, stacks: { ...confirmedArcStacks, [key]: stacks } })
          setResult(undefined)
        }}/>
      </TeamSelection>
    </fieldset>
     {(pinnedModules.length>0||excludedModules.length>0)&&<Card className="mb-5 border-amber-900/60"><CardContent className="flex flex-wrap items-center gap-2 pt-5"><div className="mr-2"><strong>{t('piece_constraints')}</strong><p className="text-xs text-slate-500">{t('constraints_next_calculation')}</p></div>{pinnedModules.map(id=><ConstraintChip key={id} id={id} kind="locked" onRemove={()=>togglePinned(id)}/>) }{excludedModules.map(id=><ConstraintChip key={id} id={id} kind="excluded" onRemove={()=>toggleExcluded(id)}/>) }<Button className="ml-auto" variant="secondary" onClick={()=>{setPinnedModules([]);setExcludedModules([])}}><X className="mr-2 size-3"/>{t('clear_all')}</Button></CardContent></Card>}
     <fieldset disabled={running||loadedProfile!==profile}><StatsEditor excludeEquipped={excludeEquipped} onExcludeEquipped={setExcludeEquipped} goalDefinitions={goalDefinitions} availableGoals={availableGoalDefinitions} disabledGoals={disabledGoals} strictGoals={strictGoals} strictMinimums={strictMinimums} goals={goals} maximums={maximums} weights={weights} availableMain={availableMainStats} onGoal={changeGoal} onMaximum={changeMaximum} onMinimum={changeMinimum} onWeight={changeWeight} onMainStats={changeMainStats} onRemove={removeGoal} onAddGoal={addGoal} onReset={resetWeights} onSave={saveSettings}/></fieldset>
     </details>
     {optimizationError&&<div className="optimization-error" role="alert"><div><strong>{t('optimization_failed')}</strong><p>{optimizationError}</p></div>{optimizationLog?.status==='error'&&<OptimizationLogDialog log={optimizationLog}/>}</div>}
     {running&&<div className="search-stop-row"><Button variant="destructive" disabled={stopping} onClick={stop}><Square className="mr-2 size-4"/>{stopping?t('stop_loading'):t('stop_and_keep')}</Button></div>}
     {running&&<SearchStatus progress={progress}/>}
     {result&&<ResultView result={result} savedBuild={savedBuildSelection} characters={workspace.characters} optimizationLog={optimizationLog} profileName={profiles.find(item=>item.id===result.profile_id)?.name || t('profile')} onSaveBuild={saveResult} reservations={reservations} pinned={pinnedModules} excluded={excludedModules} onPin={togglePinned} onExclude={toggleExcluded} goals={goalDefinitions} disabledGoals={disabledGoals} mainStats={weights.main_stats}/>}
    </>}
  </main>{saveToast&&<div className={`save-toast fixed bottom-6 right-6 z-[100] flex items-center gap-3 rounded-xl border px-4 py-3 text-sm font-semibold shadow-2xl shadow-black/50 ${saveToast.error?'border-rose-700 bg-rose-950/95 text-rose-100':'border-emerald-700 bg-emerald-950/95 text-emerald-100'}`} role={saveToast.error?'alert':'status'} aria-live={saveToast.error?'assertive':'polite'}>{saveToast.error?<CircleAlert className="size-5 text-rose-400" aria-hidden="true"/>:<CheckCircle2 className="size-5 text-emerald-400" aria-hidden="true"/>}<span>{saveToast.message}</span></div>}</div></PresentationProvider>
}

function betterArcCopy(candidate:InventoryArc,current:InventoryArc) {
  if(candidate.level!==current.level)return candidate.level>current.level
  if(candidate.star!==current.star)return candidate.star>current.star
  if(candidate.breakthrough!==current.breakthrough)return candidate.breakthrough>current.breakthrough
  return `${candidate.id.solt}:${candidate.id.serial}`<`${current.id.solt}:${current.id.serial}`
}

function Field({label,children}:{label:string;children:React.ReactNode}) { return <label className="grid gap-1.5 text-xs font-medium text-slate-400"><span>{label}</span>{children}</label> }

function ConstraintChip({id,kind,onRemove}:{id:string;kind:'locked'|'excluded';onRemove:()=>void}) { return <button onClick={onRemove} title={t('remove_constraint')} className={`flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs font-bold ${kind==='locked'?'border-emerald-700 bg-emerald-950/40 text-emerald-300':'border-red-800 bg-red-950/40 text-red-300'}`}>{kind==='locked'?<LockKeyhole className="size-3"/>:<Ban className="size-3"/>}{kind==='locked'?t('locked_state'):t('excluded_state')} · {id}<X className="size-3 opacity-60"/></button> }
