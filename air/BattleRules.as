package {
    // Only native gameplay values are shared. The host's controls, sound,
    // identity, graphics and save data stay local.
    public final class BattleRules {
        private static const flags:Array=[
            "isStandardLimit","isBankai","isGhostStep","isComboBurden","isSpecialSkill",
            "isReplaceSpecial","isSpecialMisProt","isExactMoving","isInfiniteAttack",
            "isAutoDirect","isSteelBodyFreeze","isGodLevel","originalAssist","isSlowDown",
            "isSkipStart","isAutoMathRandom","isRandomOldFighter"
        ];
        private var config:*,adapter:*,saved:Object;
        public function BattleRules(c:*,a:*){
            config=c;adapter=a;saved={};
            for each(var k:String in flags.concat(["fighterHP","fightTime","originalQi","isUploadRecord"]))saved[k]=config[k];
            adapter.localRules=saved;
            config.isUploadRecord=false;
        }
        public static function read(c:*):Object{
            var bits:uint=0;
            for(var i:int=0;i<flags.length;i++)if(c[flags[i]])bits|=1<<i;
            return {t:"phase",step:"rules",hp:c.fighterHP,seconds:c.fightTime,qi:c.originalQi,flags:bits};
        }
        public function apply(data:Object):void{
            // Go validates the numeric ranges. Zero-valued fields may be omitted.
            config.fighterHP=Number(data.hp);
            config.fightTime=int(data.seconds);
            config.originalQi=Number(data.qi||0);
            for(var i:int=0;i<flags.length;i++)config[flags[i]]=(uint(data.flags)&(1<<i))!=0;
        }
        public function restore():void{
            for(var k:String in saved)config[k]=saved[k];
            adapter.localRules=null;
        }
    }
}
